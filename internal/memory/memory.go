package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/minimagate/waffle/internal/prompt"
)

const (
	noteLimit    = 40
	journalLimit = 30
	shownEntries = 3
)

type Entry struct {
	When    string
	Session string
	Text    string
}

type Memory struct {
	mu      sync.Mutex
	dir     string
	project string
}

func New(dataDir, project string) *Memory {
	return &Memory{dir: filepath.Join(dataDir, "memory"), project: project}
}

func (m *Memory) Dir() string { return m.dir }

func (m *Memory) notesPath(scope string) (string, error) {
	switch scope {
	case "user":
		return filepath.Join(m.dir, "user.md"), nil
	case "project":
		return filepath.Join(m.dir, "projects", m.project+".md"), nil
	}
	return "", fmt.Errorf("scope must be user or project, not %q", scope)
}

func (m *Memory) journalPath() string { return filepath.Join(m.dir, "journal", m.project+".md") }

func (m *Memory) Notes(scope string) []string {
	p, err := m.notesPath(scope)
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "- ") {
			out = append(out, strings.TrimPrefix(l, "- "))
		}
	}
	return out
}

func clean(note string) string { return strings.Join(strings.Fields(note), " ") }

func Undated(n string) string {
	if len(n) >= 13 && strings.HasSuffix(n, ")") && n[len(n)-13:len(n)-11] == " (" {
		d := n[len(n)-11 : len(n)-1]
		if len(d) == 10 && d[4] == '-' && d[7] == '-' {
			ok := true
			for i, b := range d {
				if i != 4 && i != 7 && (b < '0' || b > '9') {
					ok = false
					break
				}
			}
			if ok {
				return n[:len(n)-13]
			}
		}
	}
	return n
}

func (m *Memory) Remember(scope, note string) (int, error) {
	note = clean(note)
	if note == "" {
		return 0, errors.New("the note is empty")
	}
	if _, err := m.notesPath(scope); err != nil {
		return 0, err
	}
	defer m.lock()()
	notes := m.Notes(scope)
	if has(notes, note) {
		return len(notes), nil
	}
	notes = append(notes, dated(note))
	return min(len(notes), noteLimit), m.saveNotes(scope, notes)
}

func has(notes []string, note string) bool {
	for _, n := range notes {
		if strings.EqualFold(Undated(n), note) {
			return true
		}
	}
	return false
}

func dated(note string) string { return note + " (" + time.Now().Format("2006-01-02") + ")" }

func (m *Memory) Forget(scope, text string) (int, error) {
	text = strings.ToLower(clean(text))
	if text == "" {
		return 0, errors.New("say which note to forget")
	}
	if _, err := m.notesPath(scope); err != nil {
		return 0, err
	}
	defer m.lock()()
	notes := m.Notes(scope)
	var keep, hits []string
	for _, n := range notes {
		if strings.Contains(strings.ToLower(n), text) {
			hits = append(hits, n)
		} else {
			keep = append(keep, n)
		}
	}
	for _, n := range hits {
		if strings.EqualFold(Undated(n), text) {
			hits, keep = []string{n}, without(notes, n)
			break
		}
	}
	switch len(hits) {
	case 0:
		return 0, nil
	case 1:
		return 1, m.saveNotes(scope, keep)
	}
	return 0, fmt.Errorf("%d notes contain %q, so none was removed: %s. Quote the one to forget", len(hits), text, strings.Join(hits, "; "))
}

func without(notes []string, drop string) []string {
	var out []string
	for _, n := range notes {
		if n != drop {
			out = append(out, n)
		}
	}
	return out
}

func (m *Memory) saveNotes(scope string, notes []string) error {
	p, err := m.notesPath(scope)
	if err != nil {
		return err
	}
	if len(notes) > noteLimit {
		notes = notes[len(notes)-noteLimit:]
	}
	title := "What Waffle remembers about you"
	if scope == "project" {
		title = "What Waffle remembers about " + m.project
	}
	var sb strings.Builder
	sb.WriteString("# " + title + "\n\n")
	for _, n := range notes {
		sb.WriteString("- " + n + "\n")
	}
	return write(p, sb.String())
}

func (m *Memory) lock() func() {
	m.mu.Lock()
	var f *os.File
	if os.MkdirAll(m.dir, 0o755) == nil {
		if lf, err := os.OpenFile(filepath.Join(m.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644); err == nil {
			for {
				err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX)
				if err == nil {
					f = lf
					break
				}
				if !errors.Is(err, syscall.EINTR) {
					lf.Close()
					break
				}
			}
		}
	}
	return func() {
		if f != nil {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			f.Close()
		}
		m.mu.Unlock()
	}
}

func write(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(f.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (m *Memory) Journal() []Entry {
	b, err := os.ReadFile(m.journalPath())
	if err != nil {
		return nil
	}
	var out []Entry
	for _, part := range strings.Split("\n"+string(b), "\n## ")[1:] {
		head, body, _ := strings.Cut(part, "\n")
		when, id, _ := strings.Cut(head, " · ")
		out = append(out, Entry{When: strings.TrimSpace(when), Session: strings.TrimSpace(id), Text: strings.TrimSpace(body)})
	}
	return out
}

func sanitizeJournal(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "## ") {
			lines[i] = "#" + l
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Memory) Record(e Entry) error {
	defer m.lock()()
	return m.recordLocked(e)
}

func (m *Memory) recordLocked(e Entry) error {
	e.Text = sanitizeJournal(e.Text)
	var list []Entry
	for _, old := range m.Journal() {
		if old.Session != e.Session {
			list = append(list, old)
		}
	}
	list = append(list, e)
	if len(list) > journalLimit {
		list = list[len(list)-journalLimit:]
	}
	var sb strings.Builder
	sb.WriteString("# Sessions in " + m.project + "\n")
	for _, en := range list {
		fmt.Fprintf(&sb, "\n## %s · %s\n%s\n", en.When, en.Session, en.Text)
	}
	return write(m.journalPath(), sb.String())
}

func (m *Memory) statePath() string { return filepath.Join(m.dir, "reflected.json") }

func (m *Memory) reflected() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(m.statePath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func (m *Memory) Reflected(session, leaf string) bool {
	defer m.lock()()
	return m.reflected()[session] == leaf
}

func (m *Memory) markReflected(session, leaf string) error {
	defer m.lock()()
	st := m.reflected()
	st[session] = leaf
	b, _ := json.MarshalIndent(st, "", "  ")
	return write(m.statePath(), string(b))
}

func (m *Memory) Prompt() string {
	user, project, journal := m.Notes("user"), m.Notes("project"), m.Journal()
	var sb strings.Builder
	sb.WriteString("\n<memory>\n" + prompt.MemoryIntro + "\n")
	list := func(title string, notes []string) {
		if len(notes) == 0 {
			return
		}
		sb.WriteString("\n" + title + ":\n")
		for _, n := range notes {
			sb.WriteString("- " + n + "\n")
		}
	}
	list("About the user", user)
	list("About "+m.project, project)
	if len(journal) > 0 {
		sb.WriteString("\nLast sessions in " + m.project + ", newest first. If the user picks up an open thread, you already know where it stands:\n")
		for i := len(journal) - 1; i >= max(0, len(journal)-shownEntries); i-- {
			sb.WriteString("- " + journal[i].When + ": " + strings.ReplaceAll(journal[i].Text, "\n", " ") + "\n")
		}
	}
	if len(user)+len(project)+len(journal) == 0 {
		sb.WriteString("(nothing yet: this is your first session together here)\n")
	}
	sb.WriteString("\n" + prompt.MemoryTool + "\n</memory>\n")
	return sb.String()
}
