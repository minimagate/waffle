package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	Working = "working"
	Idle    = "idle"
)

type Record struct {
	ID       string    `json:"id"`
	Title    string    `json:"title,omitempty"`
	PID      int       `json:"pid"`
	Checkout string    `json:"checkout"`
	Branch   string    `json:"branch,omitempty"`
	State    string    `json:"state"`
	Doing    string    `json:"doing,omitempty"`
	Edited   []string  `json:"edited,omitempty"`
	Started  time.Time `json:"started"`
	Updated  time.Time `json:"updated"`
}

type Entry struct {
	dir  string
	lock *os.File
	mu   sync.Mutex
	rec  Record
}

func linked(dir string) bool {
	for _, p := range []string{filepath.Dir(dir), dir} {
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func Join(dir string, rec Record) (*Entry, error) {
	if linked(dir) {
		return nil, fmt.Errorf("%s is a symlink; sessions are not shared through it", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, rec.ID+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	rec.PID = os.Getpid()
	if rec.Started.IsZero() {
		rec.Started = time.Now()
	}
	if rec.State == "" {
		rec.State = Idle
	}
	e := &Entry{dir: dir, lock: lock, rec: rec}
	if err := e.Update(func(*Record) {}); err != nil {
		e.Leave()
		return nil, err
	}
	return e, nil
}

func (e *Entry) Dir() string { return e.dir }

func (e *Entry) Record() Record {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.rec
	r.Edited = slices.Clone(r.Edited)
	return r
}

func (e *Entry) Update(change func(*Record)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lock == nil {
		return errors.New("the session left")
	}
	before, _ := json.Marshal(e.rec)
	change(&e.rec)
	after, _ := json.Marshal(e.rec)
	if string(before) == string(after) && fileExists(e.file()) {
		return nil
	}
	e.rec.Updated = time.Now()
	b, err := json.MarshalIndent(e.rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := e.file() + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, e.file())
}

func (e *Entry) Edit(path string) {
	_ = e.Update(func(r *Record) {
		if !slices.Contains(r.Edited, path) {
			r.Edited = append(r.Edited, path)
		}
	})
}

func (e *Entry) Leave() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lock == nil {
		return
	}
	_ = os.Remove(e.file())
	_ = os.Remove(filepath.Join(e.dir, e.rec.ID+".lock"))
	e.lock.Close()
	e.lock = nil
}

func (e *Entry) file() string { return filepath.Join(e.dir, e.rec.ID+".json") }

func (e *Entry) Others() []Record {
	e.mu.Lock()
	id := e.rec.ID
	e.mu.Unlock()
	var out []Record
	for _, r := range List(e.dir) {
		if r.ID != id {
			out = append(out, r)
		}
	}
	return out
}

func List(dir string) []Record {
	if linked(dir) {
		return nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Record
	for _, d := range ents {
		id, ok := strings.CutSuffix(d.Name(), ".json")
		if !ok || !d.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, d.Name()))
		if err != nil {
			continue
		}
		var r Record
		if json.Unmarshal(b, &r) != nil || r.ID != id {
			continue
		}
		if !alive(dir, id) {
			_ = os.Remove(filepath.Join(dir, id+".json"))
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

func alive(dir, id string) bool {
	path := filepath.Join(dir, id+".lock")
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return true
	}
	_ = os.Remove(path)
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
