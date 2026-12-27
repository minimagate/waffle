package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/minimagate/waffle/internal/model"
)

const protocolVersion = "2025-06-18"

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (code %d)", e.Message, e.Code) }

type conn interface {
	call(ctx context.Context, method string, params, out any) error
	notify(method string, params any) error
	close()
}

func encode(id int64, method string, params any) ([]byte, error) {
	m := map[string]any{"jsonrpc": "2.0", "method": method}
	if id > 0 {
		m["id"] = id
	}
	if params != nil {
		m["params"] = params
	}
	return json.Marshal(m)
}

func decodeResult(m message, out any) error {
	if m.Error != nil {
		return m.Error
	}
	if out == nil || len(m.Result) == 0 {
		return nil
	}
	return json.Unmarshal(m.Result, out)
}

type stdio struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	wmu      sync.Mutex
	next     atomic.Int64
	mu       sync.Mutex
	pending  map[int64]chan message
	dead     error
	stderr   tail
	exited   chan struct{}
	readDone chan struct{}
}

type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

func dialStdio(command []string, env map[string]string, dir string) (*stdio, error) {
	if len(command) == 0 {
		return nil, errors.New("command is empty")
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+os.ExpandEnv(v))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	s := &stdio{cmd: cmd, pending: map[int64]chan message{}, exited: make(chan struct{}), readDone: make(chan struct{})}
	cmd.Stderr = &s.stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		in.Close()
		pr.Close()
		pw.Close()
		return nil, err
	}
	pw.Close()
	s.in = in
	go s.read(pr)
	go s.wait(pr)
	return s, nil
}

func (s *stdio) read(pr *os.File) {
	defer close(s.readDone)
	defer pr.Close()
	br := bufio.NewReaderSize(pr, 1<<16)
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var m message
			if json.Unmarshal(line, &m) == nil {
				s.handle(m)
			}
		}
		if err != nil {
			break
		}
	}
	select {
	case <-s.exited:
	default:
		if s.cmd.Process != nil {
			_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
		}
	}
}

func (s *stdio) wait(pr *os.File) {
	werr := s.cmd.Wait()
	dead := errors.New("the server exited")
	if werr != nil {
		dead = fmt.Errorf("the server exited: %v", werr)
	}
	if t := s.stderr.String(); t != "" {
		dead = fmt.Errorf("%w: %s", dead, lastLine(t))
	}
	s.mu.Lock()
	s.dead = dead
	for id, ch := range s.pending {
		close(ch)
		delete(s.pending, id)
	}
	s.mu.Unlock()
	close(s.exited)
	select {
	case <-s.readDone:
	case <-time.After(100 * time.Millisecond):
		_ = pr.Close()
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func (s *stdio) handle(m message) {
	switch {
	case m.Method != "" && len(m.ID) > 0:
		reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
		if m.Method == "ping" {
			reply["result"] = map[string]any{}
		} else {
			reply["error"] = rpcError{Code: -32601, Message: "method not supported by waffle"}
		}
		b, _ := json.Marshal(reply)
		go func() { _ = s.write(b) }()
	case m.Method != "":
	default:
		var id int64
		if json.Unmarshal(m.ID, &id) != nil {
			return
		}
		s.mu.Lock()
		ch, ok := s.pending[id]
		delete(s.pending, id)
		s.mu.Unlock()
		if ok {
			ch <- m
		}
	}
}

func (s *stdio) write(b []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, err := s.in.Write(append(b, '\n'))
	return err
}

func (s *stdio) call(ctx context.Context, method string, params, out any) error {
	id := s.next.Add(1)
	b, err := encode(id, method, params)
	if err != nil {
		return err
	}
	ch := make(chan message, 1)
	s.mu.Lock()
	if s.dead != nil {
		s.mu.Unlock()
		return s.dead
	}
	s.pending[id] = ch
	s.mu.Unlock()
	if err := s.write(b); err != nil {
		s.forget(id)
		return err
	}
	select {
	case m, ok := <-ch:
		if !ok {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.dead
		}
		return decodeResult(m, out)
	case <-ctx.Done():
		s.forget(id)
		_ = s.notify("notifications/cancelled", map[string]any{"requestId": id, "reason": "cancelled"})
		return ctx.Err()
	}
}

func (s *stdio) forget(id int64) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *stdio) notify(method string, params any) error {
	b, err := encode(0, method, params)
	if err != nil {
		return err
	}
	return s.write(b)
}

func (s *stdio) close() {
	_ = s.in.Close()
	select {
	case <-s.exited:
		return
	case <-time.After(500 * time.Millisecond):
	}
	if s.cmd.Process != nil {
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
	}
	select {
	case <-s.exited:
	case <-time.After(2 * time.Second):
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
	}
}

type httpConn struct {
	url     string
	headers map[string]string
	bearer  func(ctx context.Context, refresh bool) (string, error)
	client  *http.Client
	next    atomic.Int64
	mu      sync.Mutex
	session string
	reinit  func(context.Context) error
}

var errExpired = errors.New("the server forgot the session")

func dialHTTP(url string, headers map[string]string) *httpConn {
	return &httpConn{url: url, headers: headers, client: &http.Client{}}
}

var ErrNeedsLogin = errors.New("needs login")

func (h *httpConn) post(ctx context.Context, body []byte) (*http.Response, error) {
	resp, err := h.send(ctx, body, false)
	if he, ok := err.(*statusErr); ok && he.code == http.StatusUnauthorized {
		if h.bearer == nil {
			return nil, fmt.Errorf("%w: %v", ErrNeedsLogin, err)
		}
		resp, err = h.send(ctx, body, true)
		if he, ok := err.(*statusErr); ok && he.code == http.StatusUnauthorized {
			return nil, fmt.Errorf("%w: %v", ErrNeedsLogin, err)
		}
	}
	return resp, err
}

type statusErr struct {
	code int
	text string
}

func (e *statusErr) Error() string { return e.text }

func (h *httpConn) send(ctx context.Context, body []byte, refresh bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocolVersion)
	req.Header.Set("User-Agent", model.UserAgent())
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}
	if h.bearer != nil {
		tok, err := h.bearer(ctx, refresh)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNeedsLogin, err)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		} else if refresh {
			return nil, &statusErr{code: http.StatusUnauthorized, text: "401 Unauthorized"}
		}
	}
	h.mu.Lock()
	sent := h.session
	h.mu.Unlock()
	if sent != "" {
		req.Header.Set("Mcp-Session-Id", sent)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		h.mu.Lock()
		h.session = sid
		h.mu.Unlock()
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		resp.Body.Close()
		var err error = &statusErr{code: resp.StatusCode, text: fmt.Sprintf("%s: %s", resp.Status, strings.TrimSpace(string(b)))}
		if resp.StatusCode == http.StatusNotFound && sent != "" {
			h.mu.Lock()
			if h.session == sent {
				h.session = ""
			}
			h.mu.Unlock()
			err = fmt.Errorf("%w (%v)", errExpired, err)
		}
		return nil, err
	}
	return resp, nil
}

func (h *httpConn) call(ctx context.Context, method string, params, out any) error {
	id := h.next.Add(1)
	b, err := encode(id, method, params)
	if err != nil {
		return err
	}
	resp, err := h.post(ctx, b)
	if errors.Is(err, errExpired) && h.reinit != nil && method != "initialize" {
		if err = h.reinit(ctx); err == nil {
			resp, err = h.post(ctx, b)
		}
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	want, _ := json.Marshal(id)
	if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		var m message
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			return fmt.Errorf("bad response: %w", err)
		}
		return decodeResult(m, out)
	}
	parseEvent := func(raw string) (bool, error) {
		var m message
		if json.Unmarshal([]byte(raw), &m) == nil && m.Method == "" && bytes.Equal(m.ID, want) {
			return true, decodeResult(m, out)
		}
		return false, nil
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<24)
	var data strings.Builder
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "data:"); ok {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(v, " "))
			continue
		}
		if line != "" || data.Len() == 0 {
			continue
		}
		raw := data.String()
		data.Reset()
		if matched, err := parseEvent(raw); matched {
			return err
		}
	}
	if data.Len() > 0 {
		if matched, err := parseEvent(data.String()); matched {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return errors.New("the stream ended without a response")
}

func (h *httpConn) notify(method string, params any) error {
	b, err := encode(0, method, params)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := h.post(ctx, b)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (h *httpConn) close() {
	h.mu.Lock()
	sid := h.session
	h.mu.Unlock()
	if sid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, h.url, nil)
	if err != nil {
		return
	}
	req.Header.Set("Mcp-Session-Id", sid)
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}
	if h.bearer != nil {
		if tok, err := h.bearer(ctx, false); err == nil && tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	if resp, err := h.client.Do(req); err == nil {
		resp.Body.Close()
	}
}
