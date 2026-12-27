package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
)

const (
	tailShare    = 4
	pruneTarget  = 6
	charsPerTok  = 4
	userQuote    = 1500
	userQuoteMax = 12000
)

func (e *Engine) threshold(m *model.Model) int {
	t := e.opt.Config.Compact.Threshold
	if limit := m.Facts.Context * 8 / 10; limit > 0 && (t <= 0 || limit < t) {
		t = limit
	}
	return t
}

type sizing struct {
	budget  int
	perChar float64
}

func (s sizing) tokens(chars int) int { return int(float64(chars) * s.perChar) }

func measure(v session.View, system string, used, budget int) sizing {
	chars := len(system) + len(v.Summary)
	for i, e := range v.Path[v.Start:] {
		if e.Kind != session.Message {
			continue
		}
		if v.Start+i < v.Pruned {
			if m, ok := session.DecodeMessage(e); ok {
				b, _ := json.Marshal(session.Pruned(m))
				chars += len(b)
				continue
			}
		}
		chars += len(e.Data)
	}
	s := sizing{budget: budget, perChar: 1.0 / charsPerTok}
	if used > 0 && chars > 0 {
		s.perChar = float64(used) / float64(chars)
	}
	return s
}

func (r *runner) maybeCompact(ctx context.Context, m *model.Model) {
	budget := r.e.threshold(m)
	if budget <= 0 || r.used == 0 || r.used < budget {
		return
	}
	used, err := r.e.compact(ctx, r.emit, r.sess, r.system+r.context, r.used, budget, false)
	if err != nil {
		if ctx.Err() == nil {
			r.emit(client.Event{Kind: client.Notice, Text: "compaction failed: " + err.Error()})
		}
		return
	}
	r.used = used
	if r.main {
		r.e.mu.Lock()
		r.e.usage.Context = used
		r.e.mu.Unlock()
	}
}

func (e *Engine) Compact(ctx context.Context) error {
	if e.Running() {
		return errors.New("waffle is working; press esc first")
	}
	e.mu.Lock()
	used := e.usage.Context
	e.mu.Unlock()
	used, err := e.compact(ctx, e.emit, e.opt.Session, e.prompt+e.context, used, e.threshold(e.Model()), true)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.usage.Context = used
	e.mu.Unlock()
	return nil
}

func (e *Engine) compact(ctx context.Context, emit func(client.Event), sess *session.Session, system string, used, budget int, force bool) (int, error) {
	v := sess.View()
	s := measure(v, system, used, budget)
	tail := tailStart(v, s)
	if !force && tail < len(v.Path) {
		if saved, n := prunable(v, tail); n > 0 && used-s.tokens(saved) <= budget*pruneTarget/10 {
			if _, err := sess.Append(session.Prune, session.PruneData{Before: v.Path[tail].ID}); err != nil {
				return used, err
			}
			freed := max(0, s.tokens(saved))
			amount := fmt.Sprintf("about %d tokens", freed)
			if freed >= 1000 {
				amount = fmt.Sprintf("about %dk tokens", freed/1000)
			}
			emit(client.Event{Kind: client.Notice, Text: fmt.Sprintf("cleared %d old tool outputs to free %s", n, amount)})
			return max(0, used-freed), nil
		}
	}
	return e.summarize(ctx, emit, sess, v, tail, s, system)
}

func tailStart(v session.View, s sizing) int {
	keep, chars := len(v.Path), 0
	for i := len(v.Path) - 1; i > v.Start; i-- {
		if v.Path[i].Kind == session.Message {
			chars += len(v.Path[i].Data)
		}
		keep = i
		if s.tokens(chars) >= s.budget/tailShare {
			break
		}
	}
	for i := keep; i < len(v.Path); i++ {
		if m, ok := session.DecodeMessage(v.Path[i]); ok && m.Role == model.Assistant {
			return i
		}
	}
	for i := keep - 1; i > v.Start; i-- {
		if m, ok := session.DecodeMessage(v.Path[i]); ok && m.Role == model.Assistant {
			return i
		}
	}
	return len(v.Path)
}

func prunable(v session.View, tail int) (saved, n int) {
	for i := max(v.Start, v.Pruned); i < tail && i < len(v.Path); i++ {
		m, ok := session.DecodeMessage(v.Path[i])
		if !ok {
			continue
		}
		after := session.Pruned(m)
		for k, b := range m.Blocks {
			if d := len(b.Text) + len(b.Data) - len(after.Blocks[k].Text) - len(after.Blocks[k].Data); d > 0 {
				saved += d
				if b.Type != model.Reasoning {
					n++
				}
			}
		}
	}
	return saved, n
}

func (e *Engine) summarize(ctx context.Context, emit func(client.Event), sess *session.Session, v session.View, tail int, s sizing, system string) (int, error) {
	if tail <= v.Start {
		return 0, errors.New("nothing to compact yet")
	}
	older := session.View{Path: v.Path[:tail], Start: v.Start, Pruned: v.Pruned, Summary: v.Summary}.Messages()
	if len(older) == 0 {
		return 0, errors.New("nothing to compact yet")
	}
	emit(client.Event{Kind: client.Compacting})
	m, err := e.opt.Registry.Resolve(ctx, e.opt.Config.Compact.Model)
	if err != nil {
		return 0, err
	}
	limit := m.Facts.Context * 3
	if limit <= 0 {
		limit = 300000
	}
	reply, err := m.Complete(ctx, model.Request{
		System:   prompt.Compact,
		Messages: []model.Message{model.UserText("<session>\n" + session.Clip(session.Render(older, 2000), limit) + "\n</session>\n\nWrite the summary.")},
		Session:  sess.ID + "-compact",
		OneShot:  true,
		Effort:   m.LowEffort(),
	})
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return 0, err
	}
	summary := strings.TrimSpace(reply.Text)
	if summary == "" {
		return 0, errors.New("the compaction model returned nothing")
	}
	summary += appendix(v.Path[:tail], e.opt.Knowledge.Repo.Root)
	kept := ""
	if tail < len(v.Path) {
		kept = v.Path[tail].ID
	}
	if _, err := sess.Append(session.Compaction, session.CompactionData{Summary: summary, KeptFrom: kept}); err != nil {
		return 0, err
	}
	emit(client.Event{Kind: client.Notice, Text: fmt.Sprintf("compacted %d messages into a summary", len(older))})
	if sess == e.opt.Session && e.opt.Reflect != nil && e.opt.Config.Memory.On() {
		e.opt.Reflect(sess.ID)
	}
	after := sess.View()
	chars := len(system) + len(summary)
	for _, en := range after.Path[after.Start:] {
		if en.Kind == session.Message {
			chars += len(en.Data)
		}
	}
	return s.tokens(chars), nil
}

func appendix(path []session.Entry, root string) string {
	var said []string
	var files []string
	seen := map[string]bool{}
	var todo []tool.TodoItem
	for _, en := range path {
		switch en.Kind {
		case session.Message:
			m, _ := session.DecodeMessage(en)
			if t := m.Said(); m.Role == model.User && t != "" {
				said = append(said, session.Clip(t, userQuote))
			}
			for _, c := range m.Calls() {
				var in struct{ Items []tool.TodoItem }
				if c.Name == "todo" && json.Unmarshal(c.Args, &in) == nil {
					todo = in.Items
				}
			}
		case session.Snapshot:
			var sd session.SnapshotData
			if json.Unmarshal(en.Data, &sd) == nil && !seen[sd.Path] {
				seen[sd.Path] = true
				files = append(files, relative(root, sd.Path))
			}
		}
	}
	var sb strings.Builder
	if len(said) > 0 {
		sb.WriteString("\n\nThe user's messages so far, word for word:\n")
		for _, t := range quoteable(said) {
			sb.WriteString("- " + strings.ReplaceAll(t, "\n", "\n  ") + "\n")
		}
	}
	if len(files) > 0 {
		sb.WriteString("\nFiles changed so far: " + strings.Join(files, ", ") + "\n")
	}
	open := false
	for _, it := range todo {
		open = open || it.Status != "done"
	}
	if open {
		sb.WriteString("\nThe checklist:\n")
		for _, it := range todo {
			fmt.Fprintf(&sb, "- [%s] %s\n", it.Status, it.Text)
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

func quoteable(said []string) []string {
	total := 0
	for _, t := range said {
		total += len(t)
	}
	if total <= userQuoteMax || len(said) <= 3 {
		return said
	}
	head := said[:2]
	budget := userQuoteMax - len(head[0]) - len(head[1])
	k := len(said)
	for k > 2 && budget-len(said[k-1]) >= 0 {
		budget -= len(said[k-1])
		k--
	}
	out := append([]string(nil), head...)
	if k > 2 {
		out = append(out, fmt.Sprintf("(%d messages in between left out)", k-2))
	}
	return append(out, said[k:]...)
}

func relative(root, path string) string {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			return filepath.Join(r, filepath.Base(p))
		}
		return p
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	if rel, err := filepath.Rel(root, resolve(path)); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	return path
}
