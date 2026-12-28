package turn_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/fake"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/turn"
)

type rig struct {
	t    *testing.T
	llm  *fake.Provider
	eng  *turn.Engine
	sess *session.Session
	dir  string
	cfg  config.Config
	mu   sync.Mutex
	seen []client.Event
	ends chan client.Event
}

type setup struct {
	headless bool
	manual   bool
	files    map[string]string
	config   func(*config.Config)
	hooks    string
	live     bool
	commit   bool
}

func newRig(t *testing.T, s setup) *rig {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "acme")
	for _, d := range []string{dir, filepath.Join(base, "waffle")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("WAFFLE_HOME", filepath.Join(base, "waffle"))
	t.Setenv("WAFFLE_FAKE_KEY", "test-key")
	if _, err := config.InstallHome(config.Dir()); err != nil {
		t.Fatal(err)
	}
	advisor := "---\nname: advisor\ndescription: Fresh-context architect. Returns a draft spec or the answer asked for.\ntools: read, grep, glob\nmodel: maple\neffort: high\n---\n\nYou advise; you never change anything.\n"
	_ = os.MkdirAll(filepath.Join(config.Dir(), "agents"), 0o755)
	if err := os.WriteFile(filepath.Join(config.Dir(), "agents", "advisor.md"), []byte(advisor), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q", "-b", "main")
	for name, body := range s.files {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if s.commit {
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	}
	if s.hooks != "" {
		if err := os.WriteFile(config.HooksPath(), []byte(s.hooks), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	llm := fake.New(t, "main", "butter", "maple", "judge", "compact")
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{"fake": {BaseURL: llm.URL(), KeyEnv: "WAFFLE_FAKE_KEY", SessionHeader: "x-opencode-session"}}
	cfg.Models = map[string]string{"fast": "fake/butter", "main": "fake/main", "maple": "fake/maple"}
	cfg.Guard.Judge, cfg.Guard.Fallback = "", "fake/judge"
	cfg.Compact.Model = "fake/compact"
	if s.config != nil {
		s.config(&cfg)
	}

	repo := knowledge.DetectRepo(dir)
	sess, err := session.Create(config.Dir(), session.Meta{Cwd: dir, Repo: repo.Name, Agent: "waffle", Tier: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return openRig(t, s, llm, cfg, dir, sess)
}

func openRig(t *testing.T, s setup, llm *fake.Provider, cfg config.Config, dir string, sess *session.Session) *rig {
	t.Helper()
	eng, err := turn.Open(context.Background(), turn.Setup{Config: cfg, Repo: knowledge.DetectRepo(dir), Cwd: dir, Session: sess, Tier: "main", Headless: s.headless, Live: s.live, MCP: true})
	if err != nil {
		t.Fatal(err)
	}
	if w := eng.Warnings(); len(w) > 0 {
		t.Fatalf("warnings: %v", w)
	}
	r := &rig{t: t, llm: llm, eng: eng, sess: sess, dir: dir, cfg: cfg, ends: make(chan client.Event, 64)}
	if !s.manual {
		go r.collect()
	}
	t.Cleanup(func() {
		eng.Close()
		sess.Close()
	})
	return r
}

func (r *rig) peer() *rig {
	r.t.Helper()
	return r.peerWith(setup{live: true})
}

func (r *rig) peerWith(s setup) *rig {
	r.t.Helper()
	sess, err := session.Create(config.Dir(), session.Meta{Cwd: r.dir, Repo: r.eng.Repo().Name, Agent: "waffle", Tier: "main"})
	if err != nil {
		r.t.Fatal(err)
	}
	return openRig(r.t, s, r.llm, r.cfg, r.dir, sess)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *rig) collect() {
	for ev := range r.eng.Events() {
		r.mu.Lock()
		r.seen = append(r.seen, ev)
		r.mu.Unlock()
		if ev.Kind == client.TurnEnd {
			r.ends <- ev
		}
	}
}

func (r *rig) send(text string) {
	r.eng.Submit(client.Parse(text, r.dir))
}

func (r *rig) end() client.Event {
	r.t.Helper()
	select {
	case ev := <-r.ends:
		return ev
	case <-time.After(20 * time.Second):
		r.t.Fatal("timed out waiting for the turn to end")
	}
	return client.Event{}
}

func (r *rig) turn(text string) client.Event {
	r.t.Helper()
	r.send(text)
	ev := r.end()
	if ev.End == client.EndError {
		r.t.Fatalf("turn error: %v", ev.Err)
	}
	return ev
}

func (r *rig) events(kind client.Kind) []client.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []client.Event
	for _, ev := range r.seen {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

func (r *rig) waitFor(kind client.Kind, n int) {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(r.events(kind)) < n {
		if time.Now().After(deadline) {
			r.t.Fatalf("timed out waiting for %d %s events", n, kind)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (r *rig) path(name string) string { return filepath.Join(r.dir, name) }

func (r *rig) read(name string) string {
	b, err := os.ReadFile(r.path(name))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func (r *rig) results() []model.Block {
	var out []model.Block
	for _, m := range r.sess.Messages() {
		for _, b := range m.Blocks {
			if b.Type == model.ToolResult {
				out = append(out, b)
			}
		}
	}
	return out
}

func (r *rig) lastResult() model.Block {
	res := r.results()
	if len(res) == 0 {
		r.t.Fatal("no tool results")
	}
	return res[len(res)-1]
}

func (r *rig) noPending() {
	r.t.Helper()
	for _, m := range []string{"main", "butter", "maple", "judge", "compact"} {
		if n := r.llm.Pending(m); n > 0 {
			r.t.Errorf("%d scripted replies for %s were never used", n, m)
		}
	}
}
