package turn

import (
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
)

func (e *Engine) Commands() []knowledge.Command { return e.opt.Knowledge.Commands() }

func (e *Engine) SetUpRepo() (client.Input, []string, error) {
	made, err := knowledge.Scaffold(e.opt.Knowledge.Repo.Root)
	if err != nil {
		return client.Input{}, made, err
	}
	return client.Parse(e.opt.Knowledge.SetupPrompt(made), e.opt.Cwd), made, nil
}

func (e *Engine) Expand(text string) (string, bool) {
	if cmd, _, _ := strings.Cut(strings.TrimSpace(text), " "); client.IsCommand(cmd) {
		return text, false
	}
	return e.opt.Knowledge.Expand(text)
}
