# Waffle

A lean coding agent for the terminal, in Go with Charm. Auto mode only: no permission prompts, a guard judges every call.

## Ontology

A **model** thinks. An **agent** is a model with **knowledge** and **tools**. A **turn** runs an agent over a **session**. Every tool call passes the **guard**, then the user's **hooks**. A **client** sends input and receives events.

| Concept | Is | Package |
|---|---|---|
| Model | A tier (butter, caramel, maple) pointing at an OpenAI-compatible endpoint | `internal/model` |
| Agent | Instructions, a tier and a tool list; the main agent and every subagent | `internal/agent` |
| Knowledge | What Waffle knows: instructions, skills, commands, memory | `internal/knowledge` |
| Tool | A named action with a schema and an effect: built in, or from an MCP server | `internal/tool`, `internal/mcp` |
| Session | The append-only JSONL tree of what happened, with snapshots and a scratchpad | `internal/session` |
| Turn | One input in; the agent works until it stops calling tools | `internal/turn` |
| Guard | Allow or block for every call: rules, trust, then a judge model | `internal/guard` |
| Hook | The user's command on a turn event | `internal/hook` |
| Client | The event and input contract; the TUI and `-p` implement it | `internal/client`, `internal/tui` |

A tool's **effect** is all the turn and the guard need: `read` runs in parallel and is allowed, `write` is allowed in the repo and the scratchpad, `exec` goes through rules, trust and the judge, `agent` starts a subagent.

## Using it

- `waffle` opens the TUI; `waffle -p "task"` runs one turn headless; `-c` continues, `-r id` resumes.
- Enter sends. While Waffle works, Enter steers the current turn and Alt+Enter queues a follow-up; Esc stops and puts queued messages back in the prompt.
- `!cmd` runs a command yourself, `&path` attaches a file, `@agent task` sends an agent, `/help` lists commands.
- The transcript prints into the terminal's scrollback and stays: replies stream paragraph by paragraph, thinking prints as a short faint note once it ends (ctrl+o shows it all), edits show a syntax-highlighted diff. Waffle checks in with you while it works instead of chaining silent tool calls.
- `/waffle` sets a repo up: it creates `.waffle/` (config, agents, commands, skills) and has the agent write `WAFFLE.md` from the code. Waffle reads `AGENTS.md` (or `CLAUDE.md`) first, then `WAFFLE.md` for what is specific to Waffle.

## Config

`~/.config/waffle/config.toml`. Everything is optional. A repo's `.waffle/config.toml` may only add `guard.deny` and `guard.block`.

```toml
skills = "~/Github/skills"

[tiers]
caramel = "go/deepseek-v4.1-flash"

[ui]
thinking = 3            # first lines of reasoning printed when it ends; 0 hides it

[guard]
allow = ["go test*", "github_*"]   # commands, or external tool names

[mcp.github]            # a local server over stdio
command = ["github-mcp-server", "stdio"]
env = { GITHUB_TOKEN = "$GITHUB_TOKEN" }
read = ["get_*", "list_*", "search_*"]   # tools the guard treats as reads

[mcp.docs]              # a remote server over streamable HTTP
url = "https://example.com/mcp"
key_cmd = "security find-generic-password -s docs-mcp -w"
tools = ["search"]      # only these

[[hooks]]
event = "after_tool"    # session_start, before_tool, after_tool, turn_end
tools = ["edit", "write"]
command = "gofmt -l \"$WAFFLE_PATH\""
```

## Extending

- **Tools from outside:** any MCP server, under `[mcp.<name>]`. Its tools appear as `<name>_<tool>`, connect in the background and join with the first message. A tool is a read when the server marks it read-only or it matches `read`; otherwise the judge sees it, and Ctrl+T trusts it for the repo. `/tools` shows every tool and server.
- **Hooks:** a shell command with the event as JSON on stdin and `WAFFLE_EVENT`, `WAFFLE_TOOL`, `WAFFLE_PATH`, `WAFFLE_SESSION` set. Exit 0 is silent, except that `session_start` output joins the prompt. Exit 2 speaks to the agent: `before_tool` blocks the call with the output as the reason, `after_tool` appends it to the result, `turn_end` makes the agent continue (three times at most). Other exits show as a note. Hooks are global only.
- **Commands:** `<skills>/commands/<name>.md` or `<repo>/.waffle/commands/<name>.md` become `/name`; `$ARGUMENTS` takes the rest of the line, or it is appended.
- **Agents:** `<skills>/agents/<name>.md` or `<repo>/.waffle/agents/<name>.md`, frontmatter `name`, `description`, `model`, `effort`, `tools`, `skills`, `context: fresh|fork`.
- **Skills:** `SKILL.md` folders under the skills root, listed in the prompt or loaded on demand.

## Memory and scratchpad

- **Memory:** Waffle keeps short notes about you (`memory/user.md`) and each repo (`memory/projects/<repo>.md`) under `~/.local/share/waffle`, with the `memory` tool, and reads them at every start together with the last few sessions in the directory. Edit the files freely; `/memory` shows them.
- **Scratchpad:** each session has `sessions/<id>/scratch`, shared with its agents, where they write and try things without touching the repo.
