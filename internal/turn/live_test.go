package turn_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/fake"
	"github.com/minimagate/waffle/internal/live"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/worktree"
)

func record(t *testing.T, main, id string) live.Record {
	t.Helper()
	for _, r := range live.List(filepath.Join(main, ".waffle", "active")) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("session %s is not live", id)
	return live.Record{}
}

func TestSessionsSeeEachOtherAndMoveIntoWorktrees(t *testing.T) {
	r := newRig(t, setup{live: true, commit: true, files: map[string]string{"README.md": "hi\n"}})
	c, _ := worktree.Locate(r.dir)
	main := c.Main

	p := r.peer()
	if !strings.Contains(p.eng.Prompt(), "<sessions>") || !strings.Contains(p.eng.Prompt(), r.sess.ID) {
		t.Fatalf("the peer's prompt does not list the first session:\n%s", p.eng.Prompt())
	}
	r.llm.Script("main",
		fake.Tool("write", map[string]any{"path": "notes.txt", "content": "peer\n"}),
		fake.Text("Wrote it."),
	)
	p.turn("write notes")
	if got := record(t, main, p.sess.ID); got.Checkout != main || len(got.Edited) != 1 || got.Edited[0] != filepath.Join(main, "notes.txt") || got.State != live.Idle {
		t.Fatalf("peer record %+v", got)
	}

	tree := filepath.Join(main, ".waffle", "worktrees", "add-docs")
	r.llm.Script("main",
		fake.Tool("sessions", map[string]any{}),
		fake.Tool("read", map[string]any{"path": "notes.txt"}),
		fake.Tool("write", map[string]any{"path": "notes.txt", "content": "mine\n"}),
		fake.Tool("worktree", map[string]any{"action": "enter", "name": "add-docs"}),
		fake.Tool("write", map[string]any{"path": "docs.md", "content": "# Docs\n"}),
		fake.Text("Done."),
	)
	r.turn("add docs")
	res := r.results()
	if len(res) != 5 {
		t.Fatalf("results %+v", res)
	}
	if s := res[0].Text; !strings.Contains(s, p.sess.ID) || !strings.Contains(s, "notes.txt (by "+p.sess.ID+")") {
		t.Errorf("sessions shows:\n%s", s)
	}
	if s := res[2].Text; res[2].IsError || !strings.Contains(s, "edited this file too") {
		t.Errorf("no warning on a file the peer edited: %+v", res[2])
	}
	if s := res[3].Text; res[3].IsError || !strings.Contains(s, "Created worktree "+tree) {
		t.Errorf("worktree enter: %+v", res[3])
	}
	if res[4].IsError {
		t.Fatalf("the write in the worktree was refused: %s", res[4].Text)
	}
	if _, err := os.Stat(filepath.Join(tree, "docs.md")); err != nil {
		t.Fatal("docs.md is not in the worktree")
	}
	if _, err := os.Stat(filepath.Join(main, "docs.md")); err == nil {
		t.Fatal("docs.md landed in the main checkout")
	}
	if got := record(t, main, r.sess.ID); got.Checkout != tree || got.Branch != "add-docs" {
		t.Fatalf("record after enter %+v", got)
	}
	if r.sess.LastMarker(session.MarkWorktree, "") != tree {
		t.Fatal("no worktree marker for resume")
	}

	r.eng.Close()
	if _, err := os.Stat(filepath.Join(main, ".waffle", "active", r.sess.ID+".json")); !os.IsNotExist(err) {
		t.Fatal("a closed session is still live")
	}
	again, err := session.Open(config.Dir(), r.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	back := openRig(t, setup{live: true}, r.llm, r.cfg, r.dir, again)
	if !strings.Contains(back.eng.Prompt(), "working directory: "+tree) {
		t.Fatalf("resume did not return to the worktree:\n%s", back.eng.Prompt())
	}
	if got := record(t, main, r.sess.ID); got.Checkout != tree {
		t.Fatalf("resumed record %+v", got)
	}
	r.noPending()
}

func TestOutsideLiveNothingIsRecorded(t *testing.T) {
	r := newRig(t, setup{commit: true})
	if _, err := os.Stat(filepath.Join(r.dir, ".waffle")); !os.IsNotExist(err) {
		t.Fatal("a session without live records made .waffle/")
	}
	if strings.Contains(r.eng.Prompt(), "<sessions>") {
		t.Fatal("the prompt lists sessions")
	}
}
