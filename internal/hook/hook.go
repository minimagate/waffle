package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/minimagate/waffle/internal/config"
)

type Event string

const (
	SessionStart Event = "session_start"
	BeforeTool   Event = "before_tool"
	AfterTool    Event = "after_tool"
	TurnEnd      Event = "turn_end"
)

const defaultTimeout = 60 * time.Second

type Payload struct {
	Event   Event           `json:"event"`
	Session string          `json:"session"`
	Cwd     string          `json:"cwd"`
	Agent   string          `json:"agent,omitempty"`
	Tool    string          `json:"tool,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
	Result  string          `json:"result,omitempty"`
	Failed  bool            `json:"failed,omitempty"`
	Reply   string          `json:"reply,omitempty"`
}

type Outcome struct {
	Context  string
	Feedback string
	Errors   []string
}

type Hooks struct {
	list []config.Hook
}

func New(list []config.Hook) (*Hooks, []string) {
	h := &Hooks{}
	var warnings []string
	for _, c := range list {
		switch Event(c.Event) {
		case SessionStart, BeforeTool, AfterTool, TurnEnd:
		default:
			warnings = append(warnings, fmt.Sprintf("hook %q: event must be session_start, before_tool, after_tool or turn_end", c.Command))
			continue
		}
		if strings.TrimSpace(c.Command) == "" {
			warnings = append(warnings, fmt.Sprintf("hook on %s: command is empty", c.Event))
			continue
		}
		for _, p := range c.Tools {
			if _, err := filepath.Match(p, ""); err != nil {
				warnings = append(warnings, fmt.Sprintf("hook %q: invalid tool pattern %q: %v", c.Command, p, err))
			}
		}
		h.list = append(h.list, c)
	}
	return h, warnings
}

func (h *Hooks) Has(ev Event) bool {
	if h == nil {
		return false
	}
	for _, c := range h.list {
		if Event(c.Event) == ev {
			return true
		}
	}
	return false
}

func (h *Hooks) Run(ctx context.Context, p Payload) Outcome {
	var out Outcome
	if h == nil {
		return out
	}
	var ctxs, feedback []string
	for _, c := range h.list {
		if ctx.Err() != nil {
			break
		}
		if Event(c.Event) != p.Event || !matches(c.Tools, p.Tool) {
			continue
		}
		text, code, err := run(ctx, c, p)
		switch {
		case err != nil:
			out.Errors = append(out.Errors, fmt.Sprintf("hook %q: %v", clip(c.Command, 60), err))
		case code == 0:
			if text != "" {
				ctxs = append(ctxs, text)
			}
		case code == 2:
			if text == "" {
				text = "(the hook gave no reason)"
			}
			feedback = append(feedback, text)
		default:
			msg := fmt.Sprintf("hook %q exited %d", clip(c.Command, 60), code)
			if text != "" {
				msg += ": " + clip(text, 300)
			}
			out.Errors = append(out.Errors, msg)
		}
	}
	out.Context = strings.Join(ctxs, "\n\n")
	out.Feedback = strings.Join(feedback, "\n\n")
	return out
}

func matches(patterns []string, name string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
	}
	return false
}

const maxOutput = 20000

type cappedBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *cappedBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if rem := maxOutput*4 - b.buf.Len(); rem > 0 {
		b.buf.Write(p[:min(rem, len(p))])
	}
	return len(p), nil
}

func (b *cappedBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func run(ctx context.Context, c config.Hook, p Payload) (string, int, error) {
	timeout := defaultTimeout
	if c.Timeout > 0 {
		timeout = time.Duration(c.Timeout) * time.Second
	}
	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	run, stop := context.WithCancel(own)
	defer stop()
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-run.Done():
		}
	}()
	in, _ := json.Marshal(p)
	cmd := exec.CommandContext(run, "sh", "-c", c.Command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	cmd.Dir = p.Cwd
	cmd.Stdin = bytes.NewReader(in)
	cmd.Env = append(os.Environ(), "WAFFLE_EVENT="+string(p.Event), "WAFFLE_SESSION="+p.Session, "WAFFLE_TOOL="+p.Tool, "WAFFLE_PATH="+argPath(p.Args))
	var buf cappedBuf
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	text := clip(strings.TrimSpace(buf.String()), maxOutput)
	switch {
	case ctx.Err() != nil:
		return text, -1, errors.New("stopped")
	case own.Err() != nil:
		return text, -1, fmt.Errorf("timed out after %s", timeout)
	}
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil {
		return text, cmd.ProcessState.ExitCode(), nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return text, exit.ExitCode(), nil
	}
	return text, 0, err
}

func argPath(args json.RawMessage) string {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &in)
	return in.Path
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
