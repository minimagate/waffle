package live

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOthersSeeEachOtherUntilTheyLeave(t *testing.T) {
	dir := t.TempDir()
	a, err := Join(dir, Record{ID: "a", Checkout: "/repo"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Join(dir, Record{ID: "b", Checkout: "/repo/.waffle/worktrees/x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Update(func(r *Record) { r.State, r.Doing = Working, "bash go test" }); err != nil {
		t.Fatal(err)
	}
	b.Edit("/repo/.waffle/worktrees/x/main.go")
	b.Edit("/repo/.waffle/worktrees/x/main.go")

	others := a.Others()
	if len(others) != 1 || others[0].ID != "b" || others[0].State != Working || len(others[0].Edited) != 1 {
		t.Fatalf("a sees %+v", others)
	}
	b.Leave()
	b.Leave()
	if others := a.Others(); len(others) != 0 {
		t.Fatalf("b left, but a still sees %+v", others)
	}
	a.Leave()
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("files left behind: %v", left)
	}
}

func TestARecordWithoutItsLockIsDead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gone.json"), []byte(`{"id":"gone","checkout":"/repo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if list := List(dir); len(list) != 0 {
		t.Fatalf("a crashed session is listed: %+v", list)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("the crashed session's files stay: %v", left)
	}
}

func TestTheSameSessionCannotJoinTwice(t *testing.T) {
	dir := t.TempDir()
	a, err := Join(dir, Record{ID: "a"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Leave()
	if _, err := Join(dir, Record{ID: "a"}); err == nil {
		t.Fatal("a second process joined with a live session's id")
	}
}
