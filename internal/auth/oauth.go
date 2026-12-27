package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

var Client = &http.Client{Timeout: 30 * time.Second}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

type PKCE struct {
	Verifier  string
	Challenge string
}

func NewPKCE() PKCE {
	v := random(32)
	sum := sha256.Sum256([]byte(v))
	return PKCE{Verifier: v, Challenge: base64.RawURLEncoding.EncodeToString(sum[:])}
}

type Callback struct {
	ln    net.Listener
	srv   *http.Server
	state string
	got   chan callbackResult
}

type callbackResult struct {
	code string
	err  error
}

func Listen(port int) (*Callback, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil && port != 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, err
	}
	c := &Callback{ln: ln, state: random(16), got: make(chan callbackResult, 1)}
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != c.state {
			http.Error(w, "This login link is not the one Waffle is waiting for.", http.StatusBadRequest)
			return
		}
		res := callbackResult{code: q.Get("code")}
		switch {
		case q.Get("error") != "":
			res.err = fmt.Errorf("%s: %s", q.Get("error"), q.Get("error_description"))
		case res.code == "":
			res.err = errors.New("the login sent no code")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		msg := "Logged in. You can close this tab and go back to Waffle."
		if res.err != nil {
			msg = "Login failed: " + html.EscapeString(res.err.Error())
		}
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Waffle</title><body style=\"font:16px system-ui;margin:4em\">%s</body>", msg)
		select {
		case c.got <- res:
		default:
		}
	})
	c.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = c.srv.Serve(ln) }()
	return c, nil
}

func (c *Callback) Redirect() string {
	return fmt.Sprintf("http://127.0.0.1:%d/callback", c.ln.Addr().(*net.TCPAddr).Port)
}

func (c *Callback) Port() int { return c.ln.Addr().(*net.TCPAddr).Port }

func (c *Callback) State() string { return c.state }

func (c *Callback) Wait(ctx context.Context) (string, error) {
	defer c.Close()
	select {
	case r := <-c.got:
		return r.code, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (c *Callback) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = c.srv.Shutdown(ctx)
}

var Open = func(u string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, u).Start()
}

func Browse(u string, say func(string)) {
	if p, err := url.Parse(u); err != nil || p.Scheme != "https" && !(p.Scheme == "http" && loopback(p.Hostname())) {
		say("The login page is not an https address, so Waffle did not open it:\n" + u)
		return
	}
	say("Opening your browser to log in. If it does not open, visit:\n" + u)
	_ = Open(u)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func SecureURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("the login endpoint %s is not https", raw)
}

func postForm(ctx context.Context, endpoint string, form url.Values, basicUser, basicPass string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basicUser != "" {
		req.SetBasicAuth(url.QueryEscape(basicUser), url.QueryEscape(basicPass))
	}
	return do(req, out)
}

func postJSON(ctx context.Context, endpoint string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return do(req, out)
}

func getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	return do(req, out)
}

type HTTPError struct {
	Code int
	Body string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%d: %s", e.Code, e.Body) }

func do(req *http.Request, out any) error {
	resp, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPError{Code: resp.StatusCode, Body: strings.TrimSpace(string(b[:min(len(b), 500)]))}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s: %w", req.URL.Host, err)
	}
	return nil
}
