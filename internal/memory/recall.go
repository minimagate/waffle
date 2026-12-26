package memory

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

const (
	recallSessions = 8
	recallHits     = 3
	recallScan     = 200
	snippetWidth   = 300
	transcriptCap  = 40000
)

func (m *Memory) Update(scope, text, note string) error {
	text, note = strings.ToLower(clean(text)), clean(note)
	if text == "" || note == "" {
		return errors.New("update needs the text of the old note and its new wording")
	}
	defer m.lock()()
	notes := m.Notes(scope)
	var hits []int
	for i, n := range notes {
		if strings.Contains(strings.ToLower(n), text) {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
		return fmt.Errorf("no %s note contains %q", scope, text)
	case 1:
		notes[hits[0]] = dated(note)
		return m.saveNotes(scope, notes)
	}
	var quoted []string
	for _, i := range hits {
		quoted = append(quoted, notes[i])
	}
	return fmt.Errorf("%d notes contain %q, so none was changed: %s. Quote the one to update", len(hits), text, strings.Join(quoted, "; "))
}

func terms(query string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if w = strings.Trim(w, `.,;:!?"'()[]{}`); len(w) >= 2 {
			out = append(out, w)
		}
	}
	return out
}

func score(text string, words []string) int {
	low := strings.ToLower(text)
	n := 0
	for _, w := range words {
		if strings.Contains(low, w) {
			n++
		}
	}
	return n
}

func snippet(text string, words []string) string {
	text = strings.Join(strings.Fields(text), " ")
	low := strings.ToLower(text)
	at := len(text)
	for _, w := range words {
		if i := strings.Index(low, w); i >= 0 && i < at {
			at = i
		}
	}
	if at == len(text) {
		at = 0
	}
	start := max(0, at-snippetWidth/3)
	for start > 0 && !strings.HasPrefix(text[start:], " ") {
		start--
	}
	end := min(len(text), start+snippetWidth)
	for end < len(text) && text[end] != ' ' {
		end++
	}
	out := strings.TrimSpace(text[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(text) {
		out += "…"
	}
	return out
}

func (m *Memory) sessions() []session.Info {
	list, err := session.List(filepath.Dir(m.dir), "")
	if err != nil {
		return nil
	}
	var out []session.Info
	for _, s := range list {
		if s.Repo == m.project {
			out = append(out, s)
		}
	}
	return out
}

func (m *Memory) Recall(query, skip string) (string, error) {
	words := terms(query)
	if len(words) == 0 {
		return m.recent(skip), nil
	}
	need := max(1, (len(words)*2+2)/3)
	var sb strings.Builder
	for _, scope := range []string{"user", "project"} {
		var hits []string
		for _, n := range m.Notes(scope) {
			if score(n, words) >= need {
				hits = append(hits, "- "+n)
			}
		}
		if len(hits) > 0 {
			fmt.Fprintf(&sb, "Notes (%s):\n%s\n\n", scope, strings.Join(hits, "\n"))
		}
	}
	journal := m.Journal()
	var entries []string
	for i := len(journal) - 1; i >= 0; i-- {
		if e := journal[i]; score(e.Text, words) >= need {
			entries = append(entries, fmt.Sprintf("- %s · session %s: %s", e.When, e.Session, strings.ReplaceAll(e.Text, "\n", " ")))
		}
	}
	if len(entries) > 0 {
		fmt.Fprintf(&sb, "Journal, newest first:\n%s\n\n", strings.Join(entries, "\n"))
	}
	found := 0
	list := m.sessions()
	for _, info := range list[:min(len(list), recallScan)] {
		if found >= recallSessions {
			break
		}
		if info.ID == skip {
			continue
		}
		s, err := session.Load(filepath.Dir(m.dir), info.ID)
		if err != nil {
			continue
		}
		var hits []string
		for _, msg := range s.Messages() {
			for _, b := range msg.Blocks {
				who := ""
				switch {
				case b.Said():
					who = "user"
				case msg.Role == model.Assistant && b.Type == model.Text:
					who = "waffle"
				}
				if who != "" && score(b.Text, words) >= need && len(hits) < recallHits {
					hits = append(hits, "  "+who+": "+snippet(b.Text, words))
				}
			}
		}
		if len(hits) > 0 {
			found++
			fmt.Fprintf(&sb, "Session %s · %s · %q\n%s\n\n", info.ID, info.Time.Local().Format("Mon 2 Jan 2006 15:04"), info.Title, strings.Join(hits, "\n"))
		}
	}
	if sb.Len() == 0 {
		return fmt.Sprintf("Nothing in memory, the journal or the last %d sessions in %s matches %q.", min(len(list), recallScan), m.project, query), nil
	}
	return strings.TrimSpace(sb.String()) + "\n\nPass a session id to read that conversation.", nil
}

func (m *Memory) recent(skip string) string {
	var sb strings.Builder
	journal := m.Journal()
	if len(journal) > 0 {
		sb.WriteString("Journal, newest first:\n")
		for i := len(journal) - 1; i >= max(0, len(journal)-recallSessions); i-- {
			e := journal[i]
			fmt.Fprintf(&sb, "- %s · session %s: %s\n", e.When, e.Session, strings.ReplaceAll(e.Text, "\n", " "))
		}
		sb.WriteString("\n")
	}
	shown := 0
	for _, info := range m.sessions() {
		if shown >= recallSessions*2 {
			break
		}
		if info.ID == skip {
			continue
		}
		if shown == 0 {
			sb.WriteString("Latest sessions, newest first:\n")
		}
		fmt.Fprintf(&sb, "- %s · %s · %q\n", info.ID, info.Time.Local().Format("Mon 2 Jan 2006 15:04"), info.Title)
		shown++
	}
	if sb.Len() == 0 {
		return "No earlier sessions in " + m.project + " yet."
	}
	return strings.TrimSpace(sb.String()) + "\n\nPass a query to search them, or a session id to read one."
}

func (m *Memory) Transcript(id string) (string, error) {
	id = strings.TrimSpace(id)
	for _, info := range m.sessions() {
		if info.ID != id {
			continue
		}
		s, err := session.Load(filepath.Dir(m.dir), id)
		if err != nil {
			return "", err
		}
		head := fmt.Sprintf("Session %s · %s · %q\n\n", id, info.Time.Local().Format("Mon 2 Jan 2006 15:04"), info.Title)
		return head + session.Clip(session.Render(s.Messages(), 0), transcriptCap), nil
	}
	return "", fmt.Errorf("no session %q in %s", id, m.project)
}
