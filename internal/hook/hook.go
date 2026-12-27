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
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/minimagate/waffle/internal/tool"
)

type Event string

const (
	SessionStart Event = "SessionStart"
	PreToolUse   Event = "PreToolUse"
	PostToolUse  Event = "PostToolUse"
	Stop         Event = "Stop"
)

const defaultTimeout = 60 * time.Second

const File = "hooks.json"

type Hook struct {
	Event   Event
	Matcher string
	Command string
	Timeout int
	match   *regexp.Regexp
}

type Payload struct {
	Event      Event           `json:"hook_event_name"`
	Session    string          `json:"session_id"`
	Transcript string          `json:"transcript_path,omitempty"`
	Cwd        string          `json:"cwd"`
	Source     string          `json:"source,omitempty"`
	Agent      string          `json:"agent,omitempty"`
	Tool       string          `json:"tool_name,omitempty"`
	Args       json.RawMessage `json:"tool_input,omitempty"`
	Result     string          `json:"tool_response,omitempty"`
	Failed     bool            `json:"tool_failed,omitempty"`
	Reply      string          `json:"last_assistant_message,omitempty"`
	Active     bool            `json:"stop_hook_active,omitempty"`
}

type Outcome struct {
	Context  string
	Feedback string
	Errors   []string
}

type Hooks struct {
	list []Hook
}

type fileFormat struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func Load(root string) (*Hooks, []string) {
	if root == "" {
		return &Hooks{}, nil
	}
	path := filepath.Join(root, File)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Hooks{}, nil
	}
	if err != nil {
		return &Hooks{}, []string{fmt.Sprintf("%s: %v", path, err)}
	}
	return Parse(b, path)
}

func Parse(b []byte, path string) (*Hooks, []string) {
	var f fileFormat
	if err := json.Unmarshal(b, &f); err != nil {
		return &Hooks{}, []string{fmt.Sprintf("%s: %v", path, err)}
	}
	var list []Hook
	var warnings []string
	events := make([]string, 0, len(f.Hooks))
	for ev := range f.Hooks {
		events = append(events, ev)
	}
	sort.Strings(events)
	for _, ev := range events {
		for _, group := range f.Hooks[ev] {
			for _, h := range group.Hooks {
				if h.Type != "command" {
					warnings = append(warnings, fmt.Sprintf("hook on %s: waffle runs only command hooks, not %q", ev, h.Type))
					continue
				}
				list = append(list, Hook{Event: Event(ev), Matcher: group.Matcher, Command: h.Command, Timeout: h.Timeout})
			}
		}
	}
	h, more := New(list)
	return h, append(warnings, more...)
}

func New(list []Hook) (*Hooks, []string) {
	h := &Hooks{}
	var warnings []string
	for _, c := range list {
		switch c.Event {
		case SessionStart, PreToolUse, PostToolUse, Stop:
		default:
			warnings = append(warnings, fmt.Sprintf("hook %q: waffle runs only SessionStart, PreToolUse, PostToolUse and Stop hooks, not %s", clip(c.Command, 60), c.Event))
			continue
		}
		if strings.TrimSpace(c.Command) == "" {
			warnings = append(warnings, fmt.Sprintf("hook on %s: command is empty", c.Event))
			continue
		}
		if m := c.Matcher; m != "" && m != "*" {
			re, err := regexp.Compile("^(?:" + m + ")$")
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("hook %q: invalid matcher %q: %v", clip(c.Command, 60), m, err))
				continue
			}
			c.match = re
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
		if c.Event == ev {
			return true
		}
	}
	return false
}

func (c Hook) matches(p Payload) bool {
	if c.match == nil {
		return true
	}
	if p.Event == SessionStart {
		return c.match.MatchString(p.Source)
	}
	return c.match.MatchString(p.Tool) || c.match.MatchString(tool.Standard(p.Tool))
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
		if c.Event != p.Event || !c.matches(p) {
			continue
		}
		stdout, stderr, code, err := run(ctx, c, p)
		switch {
		case err != nil:
			out.Errors = append(out.Errors, fmt.Sprintf("hook %q: %v", clip(c.Command, 60), err))
		case code == 0:
			text, block := reply(p.Event, stdout)
			switch {
			case block:
				feedback = append(feedback, text)
			case text != "":
				ctxs = append(ctxs, text)
			}
		case code == 2:
			text := stderr
			if text == "" {
				text = stdout
			}
			if text == "" {
				text = "(the hook gave no reason)"
			}
			feedback = append(feedback, text)
		default:
			msg := fmt.Sprintf("hook %q exited %d", clip(c.Command, 60), code)
			if text := strings.TrimSpace(stderr + "\n" + stdout); text != "" {
				msg += ": " + clip(text, 300)
			}
			out.Errors = append(out.Errors, msg)
		}
	}
	out.Context = strings.Join(ctxs, "\n\n")
	out.Feedback = strings.Join(feedback, "\n\n")
	return out
}

func reply(ev Event, stdout string) (string, bool) {
	var j struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		Specific struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
			Context  string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if !strings.HasPrefix(stdout, "{") || json.Unmarshal([]byte(stdout), &j) != nil {
		if ev == SessionStart {
			return stdout, false
		}
		return "", false
	}
	if j.Specific.Decision == "deny" && ev == PreToolUse {
		return or(j.Specific.Reason, "(the hook gave no reason)"), true
	}
	if j.Decision == "block" {
		return or(j.Reason, "(the hook gave no reason)"), true
	}
	if ev == SessionStart || ev == PostToolUse {
		return j.Specific.Context, false
	}
	return "", false
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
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

func run(ctx context.Context, c Hook, p Payload) (string, string, int, error) {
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
	p.Args = withFilePath(p.Args)
	in, _ := json.Marshal(p)
	cmd := exec.CommandContext(run, "sh", "-c", c.Command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	cmd.Dir = p.Cwd
	cmd.Stdin = bytes.NewReader(in)
	cmd.Env = append(os.Environ(), "WAFFLE_EVENT="+string(p.Event), "WAFFLE_SESSION="+p.Session, "WAFFLE_TOOL="+p.Tool, "WAFFLE_PATH="+argPath(p.Args))
	var stdout, stderr cappedBuf
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := clip(strings.TrimSpace(stdout.String()), maxOutput)
	errText := clip(strings.TrimSpace(stderr.String()), maxOutput)
	switch {
	case ctx.Err() != nil:
		return out, errText, -1, errors.New("stopped")
	case own.Err() != nil:
		return out, errText, -1, fmt.Errorf("timed out after %s", timeout)
	}
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil {
		return out, errText, cmd.ProcessState.ExitCode(), nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, errText, exit.ExitCode(), nil
	}
	return out, errText, 0, err
}

func withFilePath(args json.RawMessage) json.RawMessage {
	var m map[string]any
	if json.Unmarshal(args, &m) != nil || m == nil {
		return args
	}
	if p, ok := m["path"]; ok {
		if _, has := m["file_path"]; !has {
			m["file_path"] = p
			if b, err := json.Marshal(m); err == nil {
				return b
			}
		}
	}
	return args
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

func (h *Hooks) holds(ev Event, command string) bool {
	for _, c := range h.list {
		if c.Event == ev && c.Command == command {
			return true
		}
	}
	return false
}

func Add(root string, ev Event, command string, timeout int) (bool, error) {
	path := filepath.Join(root, File)
	doc := map[string]any{}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &doc); err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	if h, _ := Parse(b, path); len(bytes.TrimSpace(b)) > 0 && h.holds(ev, command) {
		return false, nil
	}
	events, _ := doc["hooks"].(map[string]any)
	if events == nil {
		events = map[string]any{}
	}
	handler := map[string]any{"type": "command", "command": command}
	if timeout > 0 {
		handler["timeout"] = timeout
	}
	groups, _ := events[string(ev)].([]any)
	events[string(ev)] = append(groups, map[string]any{"hooks": []any{handler}})
	doc["hooks"] = events
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, append(out, '\n'), 0o644)
}
