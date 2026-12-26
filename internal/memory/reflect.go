package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/session"
)

type Completer func(ctx context.Context, req model.Request) (model.Reply, error)

const transcriptLimit = 60000

type change struct {
	Add  []string `json:"add"`
	Drop []int    `json:"drop"`
}

type reflection struct {
	Journal string `json:"journal"`
	User    change `json:"user"`
	Project change `json:"project"`
}

func (m *Memory) Reflect(ctx context.Context, complete Completer, sess *session.Session) error {
	path := sess.PathEntries()
	leaf := sess.Leaf()
	if m.Reflected(sess.ID, leaf) {
		return nil
	}
	var msgs []model.Message
	said := false
	var last time.Time
	index := map[string]int{}
	for i, e := range path {
		index[e.ID] = i
		if msg, ok := session.DecodeMessage(e); ok {
			msgs = append(msgs, msg)
			said = said || (msg.Role == model.User && msg.Said() != "")
			last = e.Time
		}
	}
	if !said {
		return m.markReflected(sess.ID, leaf)
	}
	shown := map[string][]string{"user": m.Notes("user"), "project": m.Notes("project")}
	reply, err := complete(ctx, model.Request{
		System:   prompt.Reflect,
		Messages: []model.Message{model.UserText(m.reflectInput(shown, msgs))},
		Session:  sess.ID + "-memory",
	})
	if err != nil {
		return err
	}
	r, err := parseReflection(reply.Text)
	if err != nil {
		return err
	}
	unlock := m.lock()
	defer unlock()
	st := m.reflected()
	if prev := st[sess.ID]; prev != "" {
		if prev == leaf {
			return nil
		}
		if _, onPath := index[prev]; !onPath {
			return nil
		}
	}
	if err := m.applyLocked("user", r.User, shown["user"]); err != nil {
		return err
	}
	if err := m.applyLocked("project", r.Project, shown["project"]); err != nil {
		return err
	}
	if j := strings.TrimSpace(r.Journal); j != "" {
		if err := m.recordLocked(Entry{When: last.Local().Format("Mon 2 Jan 2006 15:04"), Session: sess.ID, Text: j}); err != nil {
			return err
		}
	}
	st[sess.ID] = leaf
	b, _ := json.MarshalIndent(st, "", "  ")
	return write(m.statePath(), string(b))
}

func (m *Memory) reflectInput(shown map[string][]string, msgs []model.Message) string {
	var sb strings.Builder
	numbered := func(title string, notes []string) {
		fmt.Fprintf(&sb, "<%s_notes>\n", title)
		for i, n := range notes {
			fmt.Fprintf(&sb, "%d. %s\n", i+1, n)
		}
		fmt.Fprintf(&sb, "</%s_notes>\n\n", title)
	}
	numbered("user", shown["user"])
	numbered("project", shown["project"])
	if j := m.Journal(); len(j) > 0 {
		fmt.Fprintf(&sb, "<previous_journal_entry>\n%s\n</previous_journal_entry>\n\n", j[len(j)-1].Text)
	}
	fmt.Fprintf(&sb, "<session repository=%q>\n%s</session>", m.project, session.Clip(session.Render(msgs, 0), transcriptLimit))
	return sb.String()
}

func parseReflection(text string) (reflection, error) {
	var r reflection
	i := strings.Index(text, "{")
	if i < 0 {
		return r, errors.New("the reflection was not JSON")
	}
	if j := strings.LastIndex(text, "}"); j > i {
		if raw, ok := model.RepairJSON(text[i : j+1]); ok {
			if err := json.Unmarshal(raw, &r); err == nil {
				return r, nil
			}
		}
	}
	raw, ok := model.RepairJSON(text[i:])
	if !ok {
		return r, errors.New("the reflection was not valid JSON")
	}
	err := json.Unmarshal(raw, &r)
	return r, err
}

func (m *Memory) applyLocked(scope string, c change, shown []string) error {
	if len(c.Add) == 0 && len(c.Drop) == 0 {
		return nil
	}
	drop := map[string]bool{}
	for _, d := range c.Drop {
		if d >= 1 && d <= len(shown) {
			drop[shown[d-1]] = true
		}
	}
	var keep []string
	for _, n := range m.Notes(scope) {
		if !drop[n] {
			keep = append(keep, n)
		}
	}
	for _, a := range c.Add {
		if a = clean(a); a != "" && !has(keep, a) {
			keep = append(keep, dated(a))
		}
	}
	return m.saveNotes(scope, keep)
}

func Spawn(sessionID string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "-reflect", sessionID)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (m *Memory) Pending(dataDir, cwd string, idle time.Duration) []string {
	list, err := session.List(dataDir, cwd)
	if err != nil {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Time.Before(list[j].Time) })
	state := func() map[string]string {
		defer m.lock()()
		return m.reflected()
	}()
	var out []string
	for _, s := range list {
		if time.Since(s.Time) < idle || time.Since(s.Time) > 30*24*time.Hour {
			continue
		}
		if prev, done := state[s.ID]; done {
			loaded, err := session.Load(dataDir, s.ID)
			if err != nil || loaded.Leaf() == prev {
				continue
			}
		}
		out = append(out, s.ID)
	}
	return out[max(0, len(out)-5):]
}
