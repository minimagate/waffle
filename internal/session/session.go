package session

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/minimagate/waffle/internal/model"
)

type Kind string

const (
	Message    Kind = "message"
	Snapshot   Kind = "snapshot"
	Compaction Kind = "compaction"
	Marker     Kind = "marker"
	Prune      Kind = "prune"
)

type Entry struct {
	ID       string          `json:"id"`
	ParentID string          `json:"parentId,omitempty"`
	Time     time.Time       `json:"time"`
	Kind     Kind            `json:"kind"`
	Data     json.RawMessage `json:"data"`
}

type SnapshotData struct {
	Path    string      `json:"path"`
	Existed bool        `json:"existed"`
	File    string      `json:"file,omitempty"`
	Mode    os.FileMode `json:"mode,omitempty"`
}

type CompactionData struct {
	Summary  string `json:"summary"`
	KeptFrom string `json:"keptFrom,omitempty"`
}

type PruneData struct {
	Before string `json:"before"`
}

type MarkerType string

const (
	MarkStart    MarkerType = "start"
	MarkRewind   MarkerType = "rewind"
	MarkBranch   MarkerType = "branch"
	MarkFork     MarkerType = "fork"
	MarkAgent    MarkerType = "agent"
	MarkMode     MarkerType = "mode"
	MarkModel    MarkerType = "model"
	MarkUsage    MarkerType = "usage"
	MarkTitle    MarkerType = "title"
	MarkWorktree MarkerType = "worktree"
	MarkError    MarkerType = "error"
)

type MarkerData struct {
	Type  MarkerType `json:"type"`
	Text  string     `json:"text,omitempty"`
	Child string     `json:"child,omitempty"`
}

type Meta struct {
	Cwd    string `json:"cwd"`
	Repo   string `json:"repo"`
	Agent  string `json:"agent"`
	Parent string `json:"parent,omitempty"`
	Tier   string `json:"tier,omitempty"`
}

type Session struct {
	ID   string
	dir  string
	Meta Meta

	mu      sync.Mutex
	file    *os.File
	entries []Entry
	index   map[string]int
	leaf    string
	next    int
}

func root(home string) string { return filepath.Join(home, "sessions") }

func newID() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

func Create(home string, meta Meta) (*Session, error) {
	s := &Session{ID: newID(), dir: root(home), Meta: meta, index: map[string]int{}}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.Path(), os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	s.file = f
	m, _ := json.Marshal(meta)
	if _, err := s.appendRaw("", Marker, mustJSON(MarkerData{Type: MarkStart, Text: string(m)})); err != nil {
		f.Close()
		s.file = nil
		return nil, err
	}
	return s, nil
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func (s *Session) Path() string { return filepath.Join(s.dir, s.ID+".jsonl") }

func (s *Session) Folder() string { return filepath.Join(s.dir, s.ID) }

func Open(home, id string) (*Session, error) {
	s, err := Load(home, id)
	if err != nil {
		return nil, err
	}
	s.file, err = os.OpenFile(s.Path(), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	if err := endLine(s.Path(), s.file); err != nil {
		s.file.Close()
		s.file = nil
		return nil, err
	}
	return s, nil
}

func Load(home, id string) (*Session, error) {
	dir := root(home)
	if id == "" || id == "last" {
		latest, err := Latest(home, "")
		if err != nil {
			return nil, err
		}
		id = latest
	}
	s := &Session{ID: id, dir: dir, index: map[string]int{}}
	f, err := os.Open(s.Path())
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<28)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		s.index[e.ID] = len(s.entries)
		s.entries = append(s.entries, e)
		s.leaf = e.ID
		var n int
		if _, err := fmt.Sscanf(e.ID, "e%d", &n); err == nil && n >= s.next {
			s.next = n + 1
		}
	}
	scanErr := sc.Err()
	f.Close()
	if scanErr != nil {
		return nil, fmt.Errorf("reading session %s: %w", id, scanErr)
	}
	if len(s.entries) > 0 {
		var md MarkerData
		_ = json.Unmarshal(s.entries[0].Data, &md)
		_ = json.Unmarshal([]byte(md.Text), &s.Meta)
	}
	return s, nil
}

func endLine(path string, f *os.File) error {
	r, err := os.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	st, err := r.Stat()
	if err != nil || st.Size() == 0 {
		return err
	}
	last := make([]byte, 1)
	if _, err := r.ReadAt(last, st.Size()-1); err != nil {
		return err
	}
	if last[0] != '\n' {
		_, err = f.Write([]byte("\n"))
	}
	return err
}

type Info struct {
	ID    string
	Cwd   string
	Repo  string
	Title string
	Time  time.Time
}

func Latest(home, cwd string) (string, error) {
	list, err := List(home, cwd)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", errors.New("no session to resume")
	}
	return list[0].ID, nil
}

func List(home, cwd string) ([]Info, error) {
	dir := root(home)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Info
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		info := Info{ID: strings.TrimSuffix(e.Name(), ".jsonl"), Time: fi.ModTime()}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<20), 1<<28)
		firstMsg := ""
		title := ""
		for i := 0; sc.Scan(); i++ {
			line := sc.Bytes()
			if i > 0 && firstMsg != "" && !strings.Contains(string(line), `"title"`) {
				continue
			}
			var en Entry
			if json.Unmarshal(line, &en) != nil {
				continue
			}
			if i == 0 {
				var md MarkerData
				var meta Meta
				_ = json.Unmarshal(en.Data, &md)
				_ = json.Unmarshal([]byte(md.Text), &meta)
				info.Cwd, info.Repo = meta.Cwd, meta.Repo
				if meta.Parent != "" {
					info.Cwd = ""
				}
				continue
			}
			switch en.Kind {
			case Marker:
				var md MarkerData
				if json.Unmarshal(en.Data, &md) == nil && md.Type == MarkTitle && md.Text != "" {
					title = firstLine(md.Text, 70)
				}
			case Message:
				if firstMsg == "" {
					var m model.Message
					if json.Unmarshal(en.Data, &m) == nil && m.Role == model.User && m.Said() != "" {
						firstMsg = firstLine(m.Said(), 70)
					}
				}
			}
		}
		scanErr := sc.Err()
		f.Close()
		if scanErr != nil {
			continue
		}
		info.Title = title
		if info.Title == "" {
			info.Title = firstMsg
		}
		if cwd != "" && info.Cwd != cwd {
			continue
		}
		if info.Title == "" {
			continue
		}
		if info.Cwd == "" && cwd == "" {
			continue
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

func firstLine(s string, n int) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (s *Session) appendRaw(parent string, kind Kind, data json.RawMessage) (Entry, error) {
	if s.file == nil {
		return Entry{}, errors.New("session is read-only")
	}
	e := Entry{ID: fmt.Sprintf("e%d", s.next), ParentID: parent, Time: time.Now().UTC(), Kind: kind, Data: data}
	b, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	if _, err := s.file.Write(append(b, '\n')); err != nil {
		return e, err
	}
	s.next++
	s.index[e.ID] = len(s.entries)
	s.entries = append(s.entries, e)
	s.leaf = e.ID
	return e, nil
}

func (s *Session) Append(kind Kind, v any) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appendRaw(s.leaf, kind, mustJSON(v))
}

func (s *Session) AppendMessage(m model.Message) (Entry, error) { return s.Append(Message, m) }

func (s *Session) appendUnder(parent string, kind Kind, v any) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.index[parent]; !ok && parent != "" {
		return Entry{}, fmt.Errorf("no entry %s", parent)
	}
	return s.appendRaw(parent, kind, mustJSON(v))
}

func (s *Session) Leaf() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leaf
}

func (s *Session) Get(id string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.index[id]
	if !ok {
		return Entry{}, false
	}
	return s.entries[i], true
}

func (s *Session) All() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.entries...)
}

func (s *Session) PathEntries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pathFrom(s.leaf)
}

func (s *Session) pathFrom(id string) []Entry {
	var rev []Entry
	for id != "" {
		i, ok := s.index[id]
		if !ok {
			break
		}
		e := s.entries[i]
		rev = append(rev, e)
		id = e.ParentID
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func DecodeMessage(e Entry) (model.Message, bool) {
	if e.Kind != Message {
		return model.Message{}, false
	}
	var m model.Message
	if json.Unmarshal(e.Data, &m) != nil {
		return m, false
	}
	return m, true
}

const summaryPrefix = "Summary of the earlier part of this session:\n\n"

type View struct {
	Path    []Entry
	Start   int
	Pruned  int
	Summary string
}

func viewOf(path []Entry) View {
	v := View{Path: path}
	index := map[string]int{}
	for i, e := range path {
		index[e.ID] = i
		switch e.Kind {
		case Compaction:
			var cd CompactionData
			_ = json.Unmarshal(e.Data, &cd)
			v.Summary, v.Start = cd.Summary, i+1
			if j, ok := index[cd.KeptFrom]; ok {
				v.Start = j
			}
		case Prune:
			var pd PruneData
			_ = json.Unmarshal(e.Data, &pd)
			if j, ok := index[pd.Before]; ok {
				v.Pruned = max(v.Pruned, j)
			}
		}
	}
	return v
}

func (v View) Messages() []model.Message {
	var out []model.Message
	if v.Summary != "" {
		out = append(out, model.UserText(summaryPrefix+v.Summary))
	}
	for i, e := range v.Path[v.Start:] {
		if m, ok := DecodeMessage(e); ok {
			if v.Start+i < v.Pruned {
				m = Pruned(m)
			}
			out = append(out, m)
		}
	}
	return normalize(out)
}

const pruneMin = 1500

func Pruned(m model.Message) model.Message {
	blocks := make([]model.Block, len(m.Blocks))
	for i, b := range m.Blocks {
		switch {
		case b.Type == model.ToolResult && b.Name != "agent" && len(b.Text) > pruneMin:
			head := b.Text[:boundary(b.Text, 300)]
			b.Text = fmt.Sprintf("[Output cleared to save context. It began: %s … Run the call again if you need it.]", strings.TrimSpace(head))
		case b.Type == model.Image:
			b = model.Block{Type: model.Text, Text: "<waffle>Image cleared to save context: " + b.Path + "</waffle>"}
		case b.Type == model.Reasoning:
			b.Text = ""
		}
		blocks[i] = b
	}
	m.Blocks = blocks
	return m
}

func (s *Session) View() View { return viewOf(s.PathEntries()) }

func (s *Session) Messages() []model.Message { return s.View().Messages() }

func normalize(msgs []model.Message) []model.Message {
	var out []model.Message
	open := map[string]bool{}
	for i, m := range msgs {
		if m.Role == model.Assistant {
			if len(out) > 0 && out[len(out)-1].Role == model.Assistant {
				last := &out[len(out)-1]
				last.Blocks = append(append([]model.Block(nil), last.Blocks...), m.Blocks...)
			} else {
				out = append(out, m)
			}
			open = map[string]bool{}
			answered := map[string]bool{}
			for j := i + 1; j < len(msgs) && msgs[j].Role == model.User; j++ {
				for _, b := range msgs[j].Blocks {
					if b.Type == model.ToolResult {
						answered[b.CallID] = true
					}
				}
			}
			var missing []model.Block
			for _, c := range m.Calls() {
				open[c.CallID] = true
				if !answered[c.CallID] {
					missing = append(missing, model.Block{Type: model.ToolResult, CallID: c.CallID, Name: c.Name, Text: "Cancelled before it ran.", IsError: true})
					delete(open, c.CallID)
				}
			}
			if len(missing) > 0 {
				out = append(out, model.Message{Role: model.User, Blocks: missing})
			}
			continue
		}
		var blocks []model.Block
		for _, b := range m.Blocks {
			if b.Type == model.ToolResult {
				if !open[b.CallID] {
					continue
				}
				delete(open, b.CallID)
			}
			blocks = append(blocks, b)
		}
		if len(blocks) == 0 {
			continue
		}
		m.Blocks = blocks
		if len(out) > 0 && out[len(out)-1].Role == model.User {
			last := &out[len(out)-1]
			last.Blocks = append(append([]model.Block(nil), last.Blocks...), m.Blocks...)
			continue
		}
		out = append(out, m)
	}
	return out
}

func (s *Session) SaveSnapshot(path string) error {
	st, err := os.Stat(path)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	sd := SnapshotData{Path: path, Existed: existed}
	if existed {
		prev, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dir := filepath.Join(s.Folder(), "snapshots")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		f, err := os.CreateTemp(dir, "*-"+filepath.Base(path))
		if err != nil {
			return err
		}
		name := filepath.Base(f.Name())
		if _, err := f.Write(prev); err != nil {
			f.Close()
			_ = os.Remove(f.Name())
			return err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(f.Name())
			return err
		}
		sd.File = name
		sd.Mode = st.Mode().Perm()
	}
	_, err = s.Append(Snapshot, sd)
	return err
}

type Rewound struct {
	Restored []string
	Text     string
}

func (s *Session) Rewind() (Rewound, error) {
	path := s.PathEntries()
	last := -1
	for i := len(path) - 1; i >= 0; i-- {
		if m, ok := DecodeMessage(path[i]); ok && m.Role == model.User && m.Said() != "" {
			last = i
			break
		}
	}
	if last < 0 {
		return Rewound{}, errors.New("nothing to rewind")
	}
	var res Rewound
	m, _ := DecodeMessage(path[last])
	res.Text = m.Said()
	seen := map[string]bool{}
	for _, e := range path[last+1:] {
		if e.Kind != Snapshot {
			continue
		}
		var sd SnapshotData
		if json.Unmarshal(e.Data, &sd) != nil || seen[sd.Path] {
			continue
		}
		seen[sd.Path] = true
		if sd.Existed {
			b, err := os.ReadFile(filepath.Join(s.Folder(), "snapshots", sd.File))
			if err != nil {
				return res, err
			}
			if err := os.MkdirAll(filepath.Dir(sd.Path), 0o755); err != nil {
				return res, err
			}
			mode := sd.Mode
			if mode == 0 {
				mode = 0o644
			}
			if err := os.WriteFile(sd.Path, b, mode); err != nil {
				return res, err
			}
		} else {
			_ = os.Remove(sd.Path)
		}
		res.Restored = append(res.Restored, sd.Path)
	}
	_, err := s.appendUnder(path[last].ParentID, Marker, MarkerData{Type: MarkRewind, Text: firstLine(res.Text, 60)})
	return res, err
}

func (s *Session) Branch(to string) error {
	_, err := s.appendUnder(to, Marker, MarkerData{Type: MarkBranch})
	return err
}

func (s *Session) Fork(home, upTo string) (*Session, error) {
	s.mu.Lock()
	if upTo != "" {
		if _, ok := s.index[upTo]; !ok {
			s.mu.Unlock()
			return nil, fmt.Errorf("no entry %s", upTo)
		}
	}
	path := s.pathFrom(upTo)
	s.mu.Unlock()
	meta := s.Meta
	child, err := Create(home, meta)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, e := range path {
		data := json.RawMessage(e.Data)
		switch e.Kind {
		case Message:
		case Compaction:
			var cd CompactionData
			_ = json.Unmarshal(e.Data, &cd)
			cd.KeptFrom = ids[cd.KeptFrom]
			data, _ = json.Marshal(cd)
		case Prune:
			var pd PruneData
			_ = json.Unmarshal(e.Data, &pd)
			if pd.Before = ids[pd.Before]; pd.Before == "" {
				continue
			}
			data, _ = json.Marshal(pd)
		default:
			continue
		}
		ne, err := child.Append(e.Kind, data)
		if err != nil {
			_ = child.Close()
			return nil, err
		}
		ids[e.ID] = ne.ID
	}
	if _, err := child.Append(Marker, MarkerData{Type: MarkFork, Text: s.ID}); err != nil {
		_ = child.Close()
		return nil, err
	}
	return child, nil
}

func (s *Session) LastMarker(kind MarkerType, fallback string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if e.Kind == Marker {
			var md MarkerData
			if json.Unmarshal(e.Data, &md) == nil && md.Type == kind {
				return md.Text
			}
		}
	}
	return fallback
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	f := s.file
	s.file = nil
	return f.Close()
}

type Node struct {
	Entry  Entry
	Text   string
	Depth  int
	OnPath bool
}

func (s *Session) UserTree() []Node {
	s.mu.Lock()
	entries := append([]Entry(nil), s.entries...)
	onPath := map[string]bool{}
	for _, e := range s.pathFrom(s.leaf) {
		onPath[e.ID] = true
	}
	s.mu.Unlock()
	children := map[string][]Entry{}
	for _, e := range entries {
		children[e.ParentID] = append(children[e.ParentID], e)
	}
	var out []Node
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		kids := children[id]
		for i, e := range kids {
			d := depth
			if len(kids) > 1 && i > 0 {
				d = depth + 1
			}
			if m, ok := DecodeMessage(e); ok && m.Role == model.User && m.Said() != "" {
				out = append(out, Node{Entry: e, Text: firstLine(m.Said(), 70), Depth: d, OnPath: onPath[e.ID]})
			}
			walk(e.ID, d)
		}
	}
	walk("", 0)
	return out
}
