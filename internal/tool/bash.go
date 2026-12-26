package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type BackgroundDone struct {
	ID      string
	Command string
	Output  string
	Code    int
}

type BashTool struct{}

func (BashTool) Name() string   { return "bash" }
func (BashTool) Effect() Effect { return Exec }
func (BashTool) Description() string {
	return "Run a shell command in bash. Each call is a fresh shell; the working directory carries over between calls. Default timeout 120s, at most 600s. Set background true for long-running work such as servers or long builds: output goes to a file you can read, and you are told when it finishes. Prefer the read, grep, glob and edit tools over cat, grep, find and sed."
}
func (BashTool) Schema() json.RawMessage {
	return schema(`"command":{"type":"string"},"timeout":{"type":"integer","description":"Seconds"},"background":{"type":"boolean"},"description":{"type":"string","description":"What it does, in a few words"}`, "command")
}

func (BashTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Command    string `json:"command"`
		Timeout    int    `json:"timeout"`
		Background bool   `json:"background"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if strings.TrimSpace(in.Command) == "" {
		return Errorf("empty command")
	}
	if in.Background {
		return runBackground(env, in.Command)
	}
	timeout := 120 * time.Second
	if in.Timeout > 0 {
		timeout = time.Duration(min(in.Timeout, 600)) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pwdFile, err := os.CreateTemp("", "waffle-pwd-*")
	if err != nil {
		return Errorf("%v", err)
	}
	pwdFile.Close()
	defer os.Remove(pwdFile.Name())
	script := `trap 'pwd -P > "$WAFFLE_PWD_FILE" 2>/dev/null' EXIT; ` + in.Command
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = env.Cwd()
	cmd.Env = append(shellEnv(), "WAFFLE_PWD_FILE="+pwdFile.Name())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var buf capped
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	cmd.Stdin = nil
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return Errorf("%v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case waitErr = <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			waitErr = <-done
		}
	}
	if b, err := os.ReadFile(pwdFile.Name()); err == nil {
		if dir := strings.TrimSpace(string(b)); dir != "" {
			env.SetCwd(dir)
		}
	}
	out := strings.TrimRight(buf.String(), "\n")
	code := 0
	if ee, ok := waitErr.(*exec.ExitError); ok {
		code = ee.ExitCode()
	}
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return Result{Content: Clip(out) + fmt.Sprintf("\n\n[timed out after %s]", timeout), IsError: true}
	case ctx.Err() != nil:
		return Result{Content: Clip(out) + "\n\n[cancelled]", IsError: true}
	case code != 0:
		if out == "" {
			out = "(no output)"
		}
		return Result{Content: Clip(out) + fmt.Sprintf("\n\n[exit %d]", code), IsError: true}
	}
	if out == "" {
		out = "(no output)"
	}
	return Result{Content: Clip(out)}
}

func shellEnv() []string {
	return append(os.Environ(), "WAFFLE=1", "GIT_PAGER=cat", "PAGER=cat", "TERM=dumb", "NO_COLOR=1")
}

func runBackground(env *Env, command string) Result {
	dir := filepath.Join(env.SessionDir, "background")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Errorf("%v", err)
	}
	logPath := filepath.Join(dir, fmt.Sprintf("%d.log", time.Now().UnixNano()))
	f, err := os.Create(logPath)
	if err != nil {
		return Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = env.Cwd()
	cmd.Env = shellEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = f
	cmd.Stderr = f
	if err := cmd.Start(); err != nil {
		f.Close()
		cancel()
		return Errorf("%v", err)
	}
	id := env.Jobs.Add("bg", Job{Kind: JobCommand, Label: command, Owner: env.Owner, Detail: "log " + logPath}, cancel, nil)
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			select {
			case <-finished:
			case <-time.After(2 * time.Second):
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
		case <-finished:
		}
	}()
	go func() {
		err := cmd.Wait()
		close(finished)
		f.Close()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		stopped := ctx.Err() != nil
		cancel()
		state := Done
		if code != 0 {
			state = Failed
		}
		end := fmt.Sprintf("exit %d", code)
		if stopped {
			end = "killed"
		}
		env.Jobs.Set(id, state, end+" · log "+logPath)
		if env.OnBgDone != nil && !stopped {
			env.OnBgDone(BackgroundDone{ID: id, Command: command, Output: logPath, Code: code})
		}
	}()
	return Result{Content: fmt.Sprintf("Started %s in the background (pid %d). Output: %s. You will be told when it finishes; stop it with jobs.", id, cmd.Process.Pid, logPath)}
}
