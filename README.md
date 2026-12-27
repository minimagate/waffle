<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/waffle-wordmark-dark.svg">
    <img src="assets/waffle-wordmark-light.svg" width="340" alt="Waffle">
  </picture>
</p>

A lean coding agent for the terminal, in Go with Charm: warm, helpful and collaborative, with no gimmicks. Auto mode only: no permission prompts, a guard judges every call.

## Ontology

A **model** thinks. An **agent** is a model with **knowledge**, **memory** and **tools**. A **turn** runs an agent over a **session**. Every tool call passes the **guard**, then the user's **hooks**. A **client** sends input and receives events.

| Concept | Is | Package |
|---|---|---|
| Model | A tier (butter, caramel, maple) pointing at an OpenAI-compatible endpoint | `internal/model` |
| Agent | Instructions, a tier and a tool list; the main agent and every subagent | `internal/agent` |
| Knowledge | What Waffle knows: instructions, skills, commands | `internal/knowledge` |
| Prompt | The main prompt, the subagent and fork wrappers, and the prompts for recaps, session titles, memory, compaction, pages and repo setup, in one place; the judge's prompt stays with the guard | `internal/prompt` |
| Memory | Notes, the journal and the reflection that keeps them current | `internal/memory` |
| Tool | A named action with a schema and an effect: built in, or from an MCP server | `internal/tool`, `internal/mcp` |
| Session | The append-only JSONL tree of what happened, with snapshots and a scratchpad | `internal/session` |
| Turn | One input in; the agent works until it stops calling tools | `internal/turn` |
| Guard | Allow or block for every call: rules, trust, then the judge | `internal/guard` |
| Hook | The user's command on a turn event | `internal/hook` |
| Client | The event and input contract; the TUI and `-p` implement it | `internal/client`, `internal/tui` |

[docs/](docs/README.md) explains how each part works.

A tool's **effect** is all the turn and the guard need: `read` runs in parallel and is allowed, `write` is allowed in the repo and the scratchpad (only inside a git repository that is not your home folder, never in `.git` or `.waffle`, and symlinks are followed to their target; anywhere else the judge decides), `exec` goes through rules, trust and the judge, `agent` starts or manages a subagent (`agent`, `jobs`). Two tools are judged even without shell commands: `web_fetch` (a `read`) of a URL you did not give, since a URL can carry data out, and `memory` (an `exec`), so a page cannot plant a note. Every shell command goes to the judge: there is no hand-written list of safe commands to slip past. Only deny rules, Waffle's own files and the length limit are checked in code first, and they can only block. Ctrl+T trusts the exact call for the repo. In plan mode the judge allows only what reads and changes nothing.

The **judge** is Jev 1.16, a decision model on OpenRouter (`OPENROUTER_API_KEY`): one call of about 250ms and about two thousandths of a cent, which returns how likely the call is to be fine and, when it is not, the block rule it breaks. That rule is the reason the agent sees. Jev sees your messages, the agent's earlier calls and the call itself, never tool output. Without a key, or when Jev fails, the `fallback` tier judges instead; when both fail, the call is blocked.

## Install

Waffle runs on macOS and Linux, on arm64 and amd64. Any one of these:

```sh
brew install minimagate/waffle/waffle
curl -fsSL https://raw.githubusercontent.com/minimagate/waffle/main/install.sh | sh
go install github.com/minimagate/waffle/cmd/waffle@latest
```

The script puts the binary in `~/.local/bin` (`WAFFLE_INSTALL_DIR` changes it, `WAFFLE_VERSION` pins one) after checking it against the release's `SHA256SUMS`. `waffle -update` replaces the binary with the newest release the same way; Homebrew installs update with `brew upgrade waffle`. `waffle -version` prints the version, and [CHANGELOG.md](CHANGELOG.md) lists what changed. In Rex, run `waffle -setup rex` once: see [the terminal](docs/clients.md#the-terminal). The first run writes Waffle's default setup into `~/.waffle`: see [where everything lives](#where-everything-lives).

Building needs Go 1.27.5 or later: `go install ./cmd/waffle` from a checkout. `scripts/release` vets and tests the tree, then builds tarballs for macOS and Linux on arm64 and amd64 into `dist/<version>/` with their `SHA256SUMS`; `scripts/publish` pushes the tagged release to GitHub with them and updates the Homebrew tap, `minimagate/homebrew-waffle`, with the formula `scripts/formula` prints.

The defaults read three keys from the environment:

- `OPENCODE_API_KEY` for the butter, caramel and maple tiers on OpenCode Go. On macOS the Keychain item `opencode-go` is tried first.
- `OPENROUTER_API_KEY` for Jev, the judge. Without it the fallback tier judges.
- `EXA_API_KEY` for web search.

## Using it

- `waffle` opens the TUI; `waffle -p "task"` runs one turn headless, and `-json` with it streams every event as a JSON line for scripts and editors; `-c` continues, `-r id` resumes, and `-r` alone picks a session to resume. Each session is named by the helper tier at its first message, and a clean exit prints the command that resumes it.
- Enter sends. While Waffle works, Enter steers the current turn and Alt+Enter queues a follow-up; Esc stops and puts queued messages back in the prompt.
- `!cmd` runs a command yourself, `&path` attaches a file, `@agent task` sends an agent, `/jobs` lists agents and background commands, `/stop [id]` stops them, `/help` lists commands.
- The transcript prints into the terminal's scrollback and stays: replies stream paragraph by paragraph, thinking prints as a short faint note once it ends (ctrl+o shows it all), edits show a diff with changed lines in green and red and the lines around them highlighted, and code in replies is highlighted too. Waffle checks in with you while it works instead of chaining silent tool calls.
- In a terminal that supports it, such as Rex, the tab shows a short name for the session and whether Waffle is working, done, waiting on your answer or blocked, what it and each subagent are doing; after a restart the terminal can bring the session back. See [docs/clients.md](docs/clients.md#the-terminal).
- Several sessions can work in one repo at once. Each sees where the others work, on which branch and which files they edited, and one that would get in another's way moves into its own worktree in `.waffle/worktrees/`, as Claude Code does with `.claude/worktrees/`. See [docs/worktrees.md](docs/worktrees.md).
- `/waffle` sets a repo up: it creates `.waffle/` (`config.toml`, `skills/`, `agents/`, `commands/`) and has the agent explore the code, run the commands it lists, and write a complete `WAFFLE.md`: overview, layout, commands, architecture, conventions, environment and pitfalls.

## Where everything lives

Like Claude Code in `~/.claude` and Codex in `~/.codex`, Waffle keeps everything in one folder, `~/.waffle` (`WAFFLE_HOME` moves it), in the formats other harnesses share.

The binary is the agent: its engine, tools, guard and every internal prompt. What it works with lives in `~/.waffle`, and all of that is yours to change: an agent is a Markdown file, a skill is a folder, the three tiers are lines in `config.toml`. On its first run, when `~/.waffle/config.toml` does not exist yet, Waffle writes its default setup there, the one it is built and tested with; it never overwrites a file after that, and `waffle -setup defaults` adds back any default you are missing. The defaults live in [home/](home) in this repository, file for file.

```
~/.waffle/
  config.toml                  settings, with every default written out
  WAFFLE.md                    your instructions to the agent; without it AGENTS.md
  skills/<name>/SKILL.md       skills, each listed in the prompt with its description:
                               how-we-work, deliver, design, stack, tools, edit-skills
  agents/<name>.md             agents, in Claude Code's frontmatter:
                               advisor, reviewer, scout, researcher
  commands/<name>.md           prompts that become /name
  hooks.json                   hooks, in the format Claude Code and Codex use
  sessions/  memory/  trust/  history.jsonl  cache/

<repo>/
  WAFFLE.md                    the repo's instructions; without it AGENTS.md, then CLAUDE.md
  .waffle/
    config.toml                the repo's guard rules, and what a new worktree copies
    skills/  agents/  commands/
    active/                    the sessions working here now, kept out of git
    worktrees/<name>/          worktrees the agent works in, kept out of git
```

A repo's `.waffle/` mirrors `~/.waffle`, and its skill, agent or command wins over a global one with the same name. Outside git only `~/.waffle` is read.

## Config

`~/.waffle/config.toml`, written with every default on the first run. A key you delete falls back to the same default. A repo's `.waffle/config.toml` may only add `guard.deny` and `guard.block`, and set `worktree.copy`.

```toml
[tiers]
caramel = "go/deepseek-v4.1-flash"

[ui]
thinking = 2            # first lines of reasoning printed when it ends; 0 hides it
recap = 5               # minutes idle before Waffle recaps where you are; 0 turns it off

[guard]
allow = ["github_*"]    # external tools that skip the judge; commands always go to it

[mcp.github]            # a local server over stdio
command = ["github-mcp-server", "stdio"]
env = { GITHUB_TOKEN = "$GITHUB_TOKEN" }
read = ["get_*", "list_*", "search_*"]   # tools the guard treats as reads

[mcp.docs]              # a remote server over streamable HTTP
url = "https://example.com/mcp"
key_cmd = "security find-generic-password -s docs-mcp -w"
tools = ["search"]      # only these
```

## Extending

- **Tools from outside:** any MCP server, under `[mcp.<name>]`. Its tools appear as `<name>_<tool>`, connect in the background and join with the first message. A tool is a read when the server marks it read-only or it matches `read`; otherwise the judge sees it, and Ctrl+T trusts it for the repo. `/tools` shows every tool and server.
- **Hooks:** `~/.waffle/hooks.json` runs `SessionStart`, `PreToolUse`, `PostToolUse` and `Stop` command hooks, with the standard JSON on stdin (`hook_event_name`, `session_id`, `cwd`, `tool_name`, `tool_input`, …). Exit 0 is silent, except that `SessionStart` output and any `additionalContext` reach the agent. Exit 2, or a JSON `decision` of `block`, speaks to the agent: `PreToolUse` blocks the call with stderr as the reason, `PostToolUse` appends it to the result, `Stop` makes the agent continue (three times at most). Other exits show as a note. See [docs/hooks.md](docs/hooks.md).
- **Commands:** `commands/<name>.md` become `/name`; `$ARGUMENTS` takes the rest of the line, or it is appended.
- **Agents:** `agents/<name>.md`, frontmatter `name`, `description`, `model`, `effort`, `tools`, `skills`, `context: fresh|fork`. The agent tool only accepts the listed names, forgiving case. Each agent gets an id such as `scout-1`: with the `jobs` tool the main agent sends a running agent a correction it reads at its next step, wakes a finished one with a follow-up (it keeps its whole conversation), or stops it. No agent gets the `memory` or `recall` tools, and none can start another.
- **Skills:** `skills/<name>/SKILL.md`. Skills written for Claude Code work as they are: the prompt maps its tool names to Waffle's.

## Memory, compaction and scratchpad

- **Memory** lives in `~/.waffle/memory` as plain Markdown you can edit: notes about you (`user.md`), notes about each repo (`projects/<repo>.md`) and a journal of what each session did and left open (`journal/<repo>.md`). All three join the prompt at every start, so Waffle knows who you are and where you left off.
- **Reflection** keeps memory current without the agent spending turns on it: when a session ends, a detached `waffle -reflect` asks the butter tier to write the journal entry and to add, merge or drop notes. It reads what you and the agent said and the calls made, never tool output or the output of your `!` commands. It also catches up on sessions that ended without one. Reflection also runs when a long session compacts, so memory stays fresh in sessions kept open for days. The `memory` tool is for "remember this", "forget that" and "change that note"; `recall` searches every note, the whole journal and earlier conversations in the repo, and reads one in full, when you refer to work that is not in the prompt; `/memory` shows it all.
- **Compaction** has two steps. When the context passes its budget (`compact.threshold`, at most 80% of the model's window), Waffle first clears old, bulky tool outputs and keeps a stub, since the agent can run the call again; the session log keeps the original. Only when that is not enough does the compaction model summarize the older part, while the recent quarter of the budget stays word for word. Waffle appends what must not be paraphrased: your messages verbatim, the files changed and the open checklist. Subagents compact the same way; `/compact` summarizes on demand.
- **Scratchpad:** each session has `sessions/<id>/scratch`, shared with its agents, where they write and try things without touching the repo.

## Testing

`go test ./...` runs every package, and `internal/turn` drives the whole harness end to end: `internal/fake` serves a scripted OpenAI-compatible stream per model (main, judge, compaction, subagents), so the loop, tools, guard, hooks, steering, cancel, rewind, pruning, summaries and subagents run for real without a network.
