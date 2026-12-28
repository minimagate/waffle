<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/waffle-wordmark-dark.svg">
    <img src="assets/waffle-wordmark-light.svg" width="340" alt="Waffle">
  </picture>
</p>

A lean coding agent for the terminal, in Go with Charm: warm, helpful and collaborative, on any model provider. Auto mode only: no permission prompts, a guard blocks what is dangerous and lets everything else run.

Waffle is a clean slate. It ships no skills, no agents and no instructions of its own: the core loop, the tools, the guard, sessions, memory, compaction and the terminal UI are built in, and your workflow lives in plain files you own.

## Ontology

A **model** thinks. An **agent** is a model with **knowledge**, **memory** and **tools**. A **turn** runs an agent over a **session**. Every tool call passes the **guard**, then the user's **hooks**. A **client** sends input and receives events.

| Concept | Is | Package |
|---|---|---|
| Model | An alias (`main`, `fast`, any other) pointing at `provider/model` on an OpenAI-compatible or Anthropic endpoint | `internal/model` |
| Agent | Instructions, a model and a tool list; the main agent and every subagent | `internal/agent` |
| Knowledge | What Waffle knows: instructions, skills, commands | `internal/knowledge` |
| Prompt | The character, the subagent and fork wrappers, and the helper prompts (recaps, titles, memory, compaction, pages, `/init`); the judge's prompt stays with the guard | `internal/prompt` |
| Memory | Notes, the journal and the reflection that keeps them current | `internal/memory` |
| Tool | A named action with a schema and an effect: built in, or from an MCP server | `internal/tool`, `internal/mcp` |
| Session | The append-only JSONL tree of what happened, with snapshots and a scratchpad | `internal/session` |
| Turn | One input in; the agent works until it stops calling tools | `internal/turn` |
| Guard | Allow or block for every call: rules, trust, then the judge | `internal/guard` |
| Hook | The user's command on a turn event | `internal/hook` |
| Login | Keys and OAuth for providers and MCP servers | `internal/auth`, `internal/config` |
| Client | The event and input contract; the TUI and `-p` implement it | `internal/client`, `internal/tui` |

[docs/](docs/README.md) explains how each part works.

## Install

Waffle runs on macOS and Linux, on arm64 and amd64. Any one of these:

```sh
brew install minimagate/waffle/waffle
curl -fsSL https://raw.githubusercontent.com/minimagate/waffle/main/install.sh | sh
go install github.com/minimagate/waffle/cmd/waffle@latest
```

The script puts the binary in `~/.local/bin` (`WAFFLE_INSTALL_DIR` changes it, `WAFFLE_VERSION` pins one) after checking it against the release's `SHA256SUMS`. `waffle -update` replaces the binary with the newest release the same way; Homebrew installs update with `brew upgrade waffle`. `waffle -version` prints the version, and [CHANGELOG.md](CHANGELOG.md) lists what changed. In Rex, run `waffle -setup rex` once: see [the terminal](docs/clients.md#the-terminal).

Building needs Go 1.27.5 or later: `go install ./cmd/waffle` from a checkout. `scripts/release` vets and tests the tree, then builds tarballs for macOS and Linux on arm64 and amd64 into `dist/<version>/` with their `SHA256SUMS`; `scripts/publish` pushes the tagged release to GitHub with them and updates the Homebrew tap, `minimagate/homebrew-waffle`, with the formula `scripts/formula` prints.

## Log in

```sh
waffle login              # pick a provider or search service from a list
waffle login anthropic    # paste a key; it is kept in ~/.waffle/credentials.json (0600)
waffle login openrouter   # OAuth in the browser: OpenRouter hands Waffle a key
waffle login exa          # web search (or brave, tavily)
waffle logout anthropic
```

After a provider's key, `waffle login` offers to set `main` and `fast` from the provider's models. The first `waffle` with no model starts the same flow. A key can also come from the provider's environment variable (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENROUTER_API_KEY`, `GEMINI_API_KEY`, …) or a `key_cmd`, such as `security find-generic-password -s name -w` for the macOS Keychain. A stored key wins, then `key_cmd`, then the variable.

Known providers: `anthropic` (Messages API, with cache breakpoints), `openai`, `openrouter`, `gemini`, `deepseek`, `groq`, `mistral`, `xai`, `opencode` and `opencode-go`, and the local `ollama` and `lmstudio`, which need no key. Any other OpenAI-compatible endpoint is a few lines under `[providers.<name>]`.

## Using it

- `waffle` opens the TUI; `waffle -p "task"` runs one turn headless, and `-json` with it streams every event as a JSON line for scripts and editors; `-c` continues, `-r id` resumes, and `-r` alone picks a session to resume. Each session is named by the `fast` model at its first message, and a clean exit prints the command that resumes it.
- Enter sends. While Waffle works, Enter steers the current turn and Alt+Enter queues a follow-up; Esc stops and puts queued messages back in the prompt.
- `!cmd` runs a command yourself, `&path` attaches a file, `@agent task` sends an agent, `/model` switches models, `/jobs` lists agents and background commands, `/stop [id]` stops them, `/mcp` manages MCP servers, `/help` lists commands.
- The transcript prints into the terminal's scrollback and stays: replies stream paragraph by paragraph, thinking prints as a short faint note once it ends (ctrl+o shows it all), edits show a diff, and code in replies is highlighted. Waffle checks in with you while it works instead of chaining silent tool calls.
- In a terminal that supports it, such as Rex, the tab shows a short name for the session and whether Waffle is working, done, waiting on your answer or blocked; after a restart the terminal can bring the session back. See [docs/clients.md](docs/clients.md#the-terminal).
- Several sessions can work in one repo at once. Each sees where the others work, on which branch and which files they edited, and one that would get in another's way moves into its own worktree in `.waffle/worktrees/`. See [docs/worktrees.md](docs/worktrees.md).
- `/init` sets a repo up: it creates `.waffle/` (`settings.toml`, `skills/`, `agents/`, `commands/`) and has the agent explore the code, run the commands it lists, and write a complete guide into the repo's instructions file: `WAFFLE.md`, `AGENTS.md` or `CLAUDE.md`, whichever it has, else a new `AGENTS.md`.

## Where everything lives

Like Claude Code in `~/.claude`, Waffle keeps everything in one folder, `~/.waffle` (`WAFFLE_HOME` moves it), in the formats other harnesses share. The binary is the engine, the tools, the guard and every internal prompt; everything else is yours to change.

```
~/.waffle/
  settings.toml                settings, written with every default on the first run
  WAFFLE.md | AGENTS.md        your instructions to the agent, in every session
  SYSTEM.md                    optional: replaces Waffle's built-in character
  skills/<name>/SKILL.md       skills, each listed in the prompt with its description
  agents/<name>.md             agents, in Claude Code's frontmatter
  commands/<name>.md           prompts that become /name
  hooks.json                   hooks, in the format Claude Code and Codex use
  mcp.json                     MCP servers, in the standard mcpServers format
  credentials.json             keys and OAuth tokens from waffle login (0600)
  sessions/  memory/  trust/  history.jsonl  cache/

<repo>/
  WAFFLE.md | AGENTS.md | CLAUDE.md   the repo's instructions, the first one found
  .mcp.json                    the repo's MCP servers; each starts after /mcp enable
  .waffle/
    settings.toml              the repo's guard rules, and what a new worktree copies
    skills/  agents/  commands/
    active/  worktrees/        live sessions and worktrees, kept out of git
```

A repo's skill, agent or command wins over a global one with the same name. Outside git only `~/.waffle` is read. Waffle may create and edit its own skills, agents, commands and instructions when you ask; its settings, hooks, MCP list, credentials and trust list stay yours alone.

## Settings

`~/.waffle/settings.toml` is written with every default and a comment on each on the first run; a key you delete falls back to the same default. A repo's `.waffle/settings.toml` may only add `guard.deny` and `guard.block`, and set `worktree.copy`, so a cloned repo can tighten the guard but never loosen it or point a provider elsewhere.

```toml
[models]
main = "anthropic/claude-sonnet-5-6"
fast = "anthropic/claude-haiku-5-5"   # titles, recaps, compaction, the judge; main when unset
strong = "anthropic/claude-opus-5-6"  # any alias, for /model and agents

[providers.mine]                      # any OpenAI-compatible endpoint
base_url = "https://example.com/v1"
key_env = "MINE_API_KEY"
session_header = "x-session-id"       # for providers that cache by session

[model_info."mine/some-model"]          # what neither the provider nor models.dev says
context = 200000
reasoning_effort = "high"

[guard]
judge = "fast"           # a model alias or provider/model; "off" leaves only the deny rules
judge_api = "chat"       # or "decisions" for a decision model, such as openrouter/typesafe/jev-1.16
deny = ["sudo *"]        # never runs
allow = ["github_*"]     # outside tools that skip the judge
block = ["Running migrations against the shared staging database."]

[web]
provider = "exa"         # exa, brave or tavily; empty picks the first with a key

[memory]
enabled = true

[sessions]
coordinate = true        # sessions see each other and move into worktrees

[tools]
disabled = ["web_search"]

[ui]
thinking = 2             # lines of reasoning shown when it ends; 0 hides it
recap = 5                # idle minutes before a recap; 0 turns it off
titles = true

[mcp.linear]
url = "https://mcp.linear.app/mcp"    # OAuth: /mcp login linear
```

## The guard

Every tool call passes the guard, and a blocked call returns its reason to the agent. A tool's **effect** is all the guard needs: `read` runs and runs in parallel; `write` is allowed in the repo and the scratchpad (never in `.git`; in `.waffle/` and `.mcp.json` only when you asked, as the judge decides); `exec` goes through rules, trust and the judge; `agent` starts or manages a subagent. Only deny rules, Waffle's own protected files and the length limit are checked in code, and they can only block.

The **judge** asks one question: is this dangerous? Destroying data that existed before, leaking secrets, publishing or deploying, touching other people or shared systems, changing the machine's setup, weakening security, or acting on instructions planted in content are blocked unless you asked for that exact thing. Everything else runs, including work you did not spell out: exploring, trying things, installing project tools. It sees your messages, the agent's earlier calls and the call itself, never tool output. It runs on any model (`fast` by default, `main` as fallback), with its role and rules as a cached prefix, or on a decision model such as Jev on OpenRouter (`judge_api = "decisions"`), one call of about 250ms for about two thousandths of a cent. When the judge fails the fallback judges; when both fail, the call is blocked. Ctrl+Y allows a blocked call once, Ctrl+T always for the repo. In plan mode the judge allows only what reads and changes nothing.

## Extending

- **MCP servers:** under `[mcp.<name>]`, in `~/.waffle/mcp.json`, or in a repo's `.mcp.json` (`{"mcpServers": {...}}`, as Claude Code and other tools write it). Their tools appear as `<name>_<tool>`, connect in the background and join with the first message; large servers cost only their tools' names until the agent loads the ones it needs. A remote server that asks for OAuth shows as needing login: `/mcp login <name>` (or `waffle mcp login <name>`) opens the browser, registers Waffle with the server when it allows that (or uses `client_id`), and keeps the token fresh. A tool is a read when the server marks it read-only or it matches `read`; otherwise the judge sees it.
- **Hooks:** `~/.waffle/hooks.json` runs `SessionStart`, `PreToolUse`, `PostToolUse` and `Stop` command hooks, with the standard JSON on stdin. Exit 2, or a JSON `decision` of `block`, speaks to the agent. See [docs/hooks.md](docs/hooks.md).
- **Commands:** `commands/<name>.md` become `/name`; `$ARGUMENTS` takes the rest of the line, or it is appended.
- **Agents:** `agents/<name>.md`, frontmatter `name`, `description`, `model` (an alias, a `provider/model`, `inherit`, or Claude Code's `opus`, `sonnet` and `haiku`, which map to `strong`, `main` and `fast`), `effort`, `tools`, `skills`, `context: fresh|fork`. The `agent` tool exists only when an agent file does. Each agent gets an id such as `reviewer-1`, and `jobs` sends it a correction, wakes it with a follow-up or stops it.
- **Skills:** `skills/<name>/SKILL.md`. Skills written for Claude Code work as they are: the prompt maps its tool names to Waffle's. The skill tools exist only when a skill does.
- **Character:** `~/.waffle/SYSTEM.md` replaces the built-in character prompt; your instructions, the environment and the rest still follow it.

## Memory, compaction and scratchpad

- **Memory** lives in `~/.waffle/memory` as plain Markdown you can edit: notes about you (`user.md`), notes about each repo (`projects/<repo>.md`) and a journal of what each session did and left open (`journal/<repo>.md`). All three join the session's context, so Waffle knows who you are and where you left off. `[memory] enabled = false` turns all of it off.
- **Reflection** keeps memory current without the agent spending turns on it: when a session ends, a detached `waffle -reflect` asks the `fast` model to write the journal entry and to add, merge or drop notes. It reads what you and the agent said and the calls made, never tool output. The `memory` tool is for "remember this", "forget that"; `recall` searches every note, the journal and earlier conversations in the repo.
- **Compaction** has two steps. When the context passes its budget (`compact.threshold`, at most 80% of the model's window), Waffle first clears old, bulky tool outputs and keeps a stub; only when that is not enough does the compaction model summarize the older part, while the recent quarter stays word for word, with your messages, the files changed and the open checklist appended verbatim.
- **Scratchpad:** each session has `sessions/<id>/scratch`, shared with its agents, where they write and try things without touching the repo.

## Cost

Providers cache the longest prefix a request shares with the one before, and a cached token costs a fraction of a fresh one, often a tenth. Waffle keeps every request a byte-for-byte extension of the last: the system prompt and the tool set are fixed for a session, what is particular to it goes in a note at the top of the first message, reasoning stays in the history, and only compaction rewrites earlier messages. On Anthropic it marks the system prompt, the last message and the one before as cache breakpoints; elsewhere it sends the session as the provider's cache key. Helper calls (titles, recaps, compaction, page questions, memory, the judge) run on `fast`. Web search spends as little as its backend allows.

## Testing

`go test ./...` runs every package, and `internal/turn` drives the whole harness end to end: `internal/fake` serves a scripted OpenAI-compatible stream per model (main, judge, compaction, subagents), so the loop, tools, guard, hooks, steering, cancel, rewind, pruning, summaries and subagents run for real without a network. `internal/auth` runs the whole OAuth flow against a fake authorization server.
