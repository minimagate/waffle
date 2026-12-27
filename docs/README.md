# How Waffle works

Waffle is a coding agent for the terminal. This folder explains how each part works, for anyone changing the code. The [main README](../README.md) is for using it.

## The words

- A **model** thinks: an alias (`main`, `fast` or your own) or a `provider/model` slug, served over OpenAI Chat Completions or Anthropic Messages.
- An **agent** is a model with **knowledge**, **memory** and **tools**. The main agent is Waffle; subagents are smaller copies sent off with one task.
- **Knowledge** is what Waffle reads before it starts: instructions, skills and commands.
- **Memory** is what Waffle learned in earlier sessions: notes and a journal.
- A **tool** is a named action with a schema and an **effect** (read, write, exec, agent).
- A **session** is the append-only log of everything that happened, stored as a tree.
- A **turn** is one input in; the agent works until it stops calling tools.
- The **guard** allows or blocks every tool call. **Hooks** are the user's own commands on turn events.
- A **client** sends input and shows events: the TUI or headless `-p`.

## The layers

Each package imports only the ones below it.

```
cmd/waffle                 wires everything, parses flags, runs a client
tui  greetings             the interactive client and its opening lines
turn                       the engine: turns, the agent loop, subagents, compaction
agent  knowledge  memory   who runs and what it knows (agent uses knowledge)
guard  hook  mcp  auth     what may run, tools from outside, and logging in
session  tool  client      the log, the built-in tools, the client contract
model                      talking to model providers
config  prompt             settings and every prompt text
```

`internal/fake` is a scripted model provider for tests.

## One turn, end to end

1. The client parses the line into an `Input` (`client.Parse`) and calls `Engine.Submit`.
2. The engine appends the user message to the session and starts a `runner` loop.
3. The runner sends the system prompt, the session's messages and the tool schemas to the model, and streams text and reasoning out as events.
4. If the reply has tool calls, each one passes the guard, then the `PreToolUse` hooks, runs, then the `PostToolUse` hooks. Read and agent calls run in parallel.
5. The results go back into the session and the loop repeats. When a reply has no calls, the `Stop` hooks may ask for more; otherwise the turn ends with a `TurnEnd` event.
6. When the session ends, a detached `waffle -reflect` updates memory.

## Where things live

Everything Waffle keeps is in `~/.waffle`, which `WAFFLE_HOME` moves; a repository adds its own files beside its code.

| Path | What |
|---|---|
| `~/.waffle/settings.toml` | Settings ([config](config.md)) |
| `~/.waffle/credentials.json` | Keys and OAuth tokens from `waffle login` ([config](config.md#keys-and-credentials)) |
| `~/.waffle/mcp.json` | MCP servers in the standard format ([mcp](mcp.md)) |
| `~/.waffle/WAFFLE.md` (or `AGENTS.md`), `SYSTEM.md`, `skills/`, `agents/`, `commands/` | Global instructions, an optional character, skills, agents and commands, all the user's own ([knowledge](knowledge.md#a-clean-slate)) |
| `~/.waffle/hooks.json` | Hooks ([hooks](hooks.md)) |
| `~/.waffle/sessions/<id>.jsonl` | A session log ([session](session.md)) |
| `~/.waffle/sessions/<id>/` | Its scratchpad, file snapshots and background logs |
| `~/.waffle/memory/` | Notes and journals ([memory](memory.md)) |
| `~/.waffle/trust/<repo>-<hash>.toml` | Calls the user allowed always ([guard](guard.md)) |
| `~/.waffle/history.jsonl` | Prompt history |
| `~/.waffle/cache/models-<provider>.json` | Model facts, refreshed daily |
| `<repo>/WAFFLE.md` (or `AGENTS.md`, `CLAUDE.md`) | The repo's instructions |
| `<repo>/.waffle/` | The repo's guard rules (`settings.toml`), skills, agents and commands |
| `<repo>/.mcp.json` | The repo's MCP servers, each started after `/mcp enable` |
| `<repo>/.waffle/active/`, `worktrees/` | Live sessions and worktrees, kept out of git ([sessions and worktrees](worktrees.md)) |

## The parts

- [Model](model.md): aliases, providers, the two wires, facts, cost
- [Session](session.md): the log, the tree, snapshots, rewind and fork
- [Turn](turn.md): the engine, the loop, steering, subagents, compaction
- [Tools](tools.md): the built-in tools and their environment
- [Sessions and worktrees](worktrees.md): who works where, and worktrees in `.waffle/worktrees`
- [Guard](guard.md): rules, trust and the judge
- [Knowledge and agents](knowledge.md): instructions, skills, commands, agents, prompts
- [Memory](memory.md): notes, the journal, reflection
- [Hooks](hooks.md): the user's commands on turn events
- [MCP](mcp.md): tools from outside
- [Clients](clients.md): the event contract, headless and the TUI
- [Config](config.md): settings and how they merge

## Checking a change

`go test ./...` runs every package. `internal/turn` drives the whole harness against `internal/fake`, so the loop, tools, guard, hooks, steering, rewind, compaction and subagents all run for real without a network. `waffle -print-prompt` shows the main prompt; `waffle -guard "cmd"` asks the guard about one command.
