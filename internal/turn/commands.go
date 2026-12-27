package turn

import (
	"strings"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/knowledge"
)

func (e *Engine) Commands() []knowledge.Command { return e.opt.Knowledge.Commands() }

func (e *Engine) SetUpRepo() client.Input {
	return client.Parse(e.opt.Knowledge.SetupPrompt(), e.opt.Cwd)
}

func (e *Engine) Expand(text string) (string, bool) {
	if cmd, _, _ := strings.Cut(strings.TrimSpace(text), " "); client.IsCommand(cmd) {
		return text, false
	}
	return e.opt.Knowledge.Expand(text)
}
