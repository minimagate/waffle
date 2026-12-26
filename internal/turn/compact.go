package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

const compactPrompt = `You compact a coding session so work can continue in a fresh context. Write a summary another engineer could pick up from without the transcript.

Include, in this order:
1. The user's goal and every explicit instruction, preference or limit they gave, in their words where it matters.
2. What has been done: files created or changed (paths), commands that matter and their outcome, decisions and why.
3. The current state: what works, what fails (exact errors), what was being tried last.
4. What is left to do next.

Be concrete: paths, names, numbers, error messages. No preamble.`

func (e *Engine) threshold(m *model.Model) int {
	t := e.opt.Config.Compact.Threshold
	if limit := m.Facts.Context * 8 / 10; limit > 0 && (t <= 0 || limit < t) {
		t = limit
	}
	return t
}

func (e *Engine) maybeCompact(ctx context.Context, m *model.Model) error {
	e.mu.Lock()
	used := e.usage.Context
	e.mu.Unlock()
	if used == 0 || used < e.threshold(m) {
		return nil
	}
	return e.Compact(ctx)
}

func isTurnStart(m model.Message) bool {
	if m.Role != model.User {
		return false
	}
	for _, b := range m.Blocks {
		if b.Type == model.ToolResult {
			return false
		}
	}
	return true
}

func render(msgs []model.Message) string {
	var sb strings.Builder
	for _, m := range msgs {
		for _, b := range m.Blocks {
			switch b.Type {
			case model.Text:
				fmt.Fprintf(&sb, "[%s] %s\n\n", m.Role, b.Text)
			case model.ToolCall:
				fmt.Fprintf(&sb, "[tool call] %s %s\n\n", b.Name, truncate(string(b.Args), 2000))
			case model.ToolResult:
				fmt.Fprintf(&sb, "[tool result %s] %s\n\n", b.Name, truncate(b.Text, 3000))
			}
		}
	}
	return sb.String()
}

func (e *Engine) Compact(ctx context.Context) error {
	path := e.opt.Session.PathEntries()
	var starts []int
	for i, en := range path {
		if m, ok := session.DecodeMessage(en); ok && isTurnStart(m) {
			starts = append(starts, i)
		}
	}
	keepIdx := -1
	switch {
	case len(starts) >= 3:
		keepIdx = starts[len(starts)-2]
	case len(starts) == 2:
		keepIdx = starts[1]
	}
	prevStart, prevSummary := 0, ""
	for i, en := range path {
		if en.Kind != session.Compaction {
			continue
		}
		var cd session.CompactionData
		_ = json.Unmarshal(en.Data, &cd)
		prevSummary, prevStart = cd.Summary, i+1
		for j := 0; j < i; j++ {
			if path[j].ID == cd.KeptFrom {
				prevStart = j
			}
		}
	}
	if keepIdx <= prevStart {
		keepIdx = len(path)
	}
	var toSummarize []model.Message
	if prevSummary != "" {
		toSummarize = append(toSummarize, model.UserText(session.SummaryPrefix+prevSummary))
	}
	for _, en := range path[prevStart:keepIdx] {
		if m, ok := session.DecodeMessage(en); ok {
			toSummarize = append(toSummarize, m)
		}
	}
	keptFrom := ""
	if keepIdx < len(path) {
		keptFrom = path[keepIdx].ID
	}
	if len(toSummarize) == 0 || (prevSummary != "" && len(toSummarize) == 1) {
		return errors.New("nothing to compact yet")
	}
	e.emit(client.Event{Kind: client.Compacting})
	m, err := e.opt.Registry.Resolve(ctx, e.opt.Config.Compact.Model)
	if err != nil {
		return err
	}
	text := render(toSummarize)
	if limit := m.Facts.Context * 3; limit > 0 && len(text) > limit {
		text = text[len(text)-limit:]
	}
	reply, err := m.Complete(ctx, model.Request{
		System:   compactPrompt,
		Messages: []model.Message{model.UserText("<session>\n" + text + "\n</session>\n\nWrite the summary.")},
		Session:  e.opt.Session.ID + "-compact",
		Effort:   lowEffort(m),
	})
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return err
	}
	summary := strings.TrimSpace(reply.Text)
	if summary == "" {
		return errors.New("the compaction model returned nothing")
	}
	if _, err := e.opt.Session.Append(session.Compaction, session.CompactionData{Summary: summary, KeptFrom: keptFrom}); err != nil {
		return err
	}
	e.mu.Lock()
	e.usage.Context = 0
	e.mu.Unlock()
	e.emit(client.Event{Kind: client.Notice, Text: fmt.Sprintf("compacted %d messages into a summary", len(toSummarize))})
	return nil
}
