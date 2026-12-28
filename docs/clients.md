# Clients

A client sends input to the engine and shows what comes back. `internal/client` is the contract; `internal/tui` and headless `-p` implement it.

## The contract

**Input.** `client.Parse` reads a line:

- `!cmd` is a shell command the user runs (`Engine.Bang`); its output joins the conversation as data, not as the user's words.
- `/name` is a built-in command when it is in `client.Commands`; callers expand user commands first with `Engine.Expand`.
- `@agent task` at the start asks the agent to send that agent.
- `&path` attaches a file: images as images, text up to 100,000 bytes.
- Anything else is a message.

**Events.** The engine sends `client.Event`s on one channel: `turn.start`, `text.delta`, `reasoning.delta`, `tool.start`, `tool.end`, `call.blocked`, `steered`, `agent.start`, `agent.end`, `compacting`, `retrying`, `background.done`, `notice` and `turn.end`. `Agent` and `Child` say which subagent an event comes from. `turn.end` carries how it ended: `done`, `cancelled`, `error` or `blocked`.

`client.Summary` turns a tool call into its one-line label, the same in every client.

## Headless

`waffle -p "task"` (or `-p -` for stdin) runs one turn and prints the final reply on stdout. Blocks and notices go to stderr; `-v` adds every call. Exit codes: 0 done, 1 error, 3 blocked by the guard, 130 cancelled. There is no user to override a block, and subagents run inline.

With `-json`, `client.Stream` prints every event as one JSON object per line instead, for scripts, CI and editors: `type` is the event kind, with `agent`, `child`, `title`, `text`, `call` (`id`, `name`, `args`), `result` (`content`, `is_error`, `diff`, `by`), `reason`, `end` and `error` when they apply. `cmd/waffle` then prints a last line of `type` `result` carrying `exit`, the final reply as `text`, the `session` id to resume and `usage` (`in`, `out`, `cost`). The exit codes are the same.

## The TUI

The TUI is a Bubble Tea program in two parts.

**The transcript** is printed into the terminal's own scrollback and stays there. Each finished item is a `block`, a function from width to text: replies, tool calls with their result, diffs, notes. Blocks are rendered once and printed; on resize, the whole transcript is reprinted at the new width after a short pause. Output is wrapped in synchronized-update escapes so redraws do not flicker.

**The live area** at the bottom is redrawn on every frame: the working line, the paragraph being streamed, running agents, the prompt box and the status line with the model, context and cost. Replies are printed paragraph by paragraph as they complete.

| File | Holds |
|---|---|
| `tui.go` | The program, its state and the update loop |
| `events.go` | Turning engine events into blocks and live state |
| `blocks.go`, `diff.go`, `markdown.go`, `recap.go`, `memory.go` | Rendering each kind of block |
| `transcript.go`, `output.go` | Printing to scrollback and synced output |
| `view.go`, `working.go`, `header.go`, `saying.go`, `sprite.go` | The live area, greeting line and pixel waffle |
| `status.go` | What the terminal is told: the tab title, the program status and the resume command |
| `prompt.go`, `history.go`, `complete.go`, `picker.go` | Typing: keys, history and search, completion of `/`, `@` and `&`, pickers |
| `commands.go` | Built-in commands |
| `layout.go`, `text.go`, `tint.go` | Indents, text helpers, prompt tinting |
| `palette.go`, `theme.go` | Every colour, dark and light, and the styles built from them |

Every colour lives in `palette.go`: neutrals with a faint cool undertone, status, diff, accent, the working shimmer (pure grey), the syntax colours and the order of agent hues. Status and diff share two families: a jade green for success and added lines, a raspberry for failure and removed lines, each a deep background, a vivid text colour and a saturated status colour; warnings are a burnt orange. Changed diff lines take their family's text colour whole, and the lines around them keep syntax highlighting. Syntax colours are gold, orange, bourbon, dark red and a deep sapphire, shared by diffs and code blocks in replies. `theme.go` turns the palette into styles and registers the chroma styles `waffle-dark` and `waffle-light`; only `sprite.go` also holds the pixel waffle's own hex colours.

Text starts with a capital: tool names, notes, errors and labels. After a `·`, and in key hints such as `ctrl+o to read`, it stays lowercase.

Marks: `◆` is the user, `➜` (dimmed) an agent reply, `⏺` a tool call or event coloured by its outcome, `✻` the end of a turn. Each running subagent takes the first free hue, warm first (gold, orange, bourbon, then blue), for its spinner and name shimmer.

Commands that need a fresh process, `/new`, `/resume` and `/fork`, quit the TUI with new arguments, and `cmd/waffle` re-executes itself with them. After five idle minutes (`ui.recap`) the TUI asks the `fast` model for a one-line recap of where things stand.

## The terminal

Waffle tells the terminal what it is doing, the way other coding agents do, so a terminal like Rex can show it in its tabs and session list.

- **Tab title.** At the first message the `fast` model names the session (`ui.titles`) in a few words and saves the name as a `title` marker; until then the title is `Waffle · <repo>`. A resumed session keeps its name, and one from before names was introduced is named on resume. `session.List` shows the name in the `/resume` picker, falling back to the first message.
- **Program status** ([OSC 7501](https://www.superlogical.com/rex/docs/build/program-status)), as `app=waffle`: `working` with what is happening now (the running tool call, else compacting, the active todo, a subagent, writing or thinking), `done` with the first line of the reply once a turn ends, `blocked` (question) with the question when the reply ends by asking one, `error` with the error, and `blocked` (permission) when the guard blocked a call in the last turn. A key press or the pane gaining focus turns `done`, `error` and a question back to `idle`; a cancelled turn is `idle`. Each running subagent has its own child record, `agent/<child session>`, titled with the agent's name and saying what it runs; it is cleared when the agent ends.
- **Resume** ([OSC 7577](https://www.superlogical.com/rex/docs/build/program-resume)): when the terminal sets `OSC7577_TOKEN`, Waffle reports `waffle -r <session>` in its directory, again after `/new`, `/resume` and `/fork`, and clears it on `/exit`, Ctrl+D or a double Ctrl+C. It takes the token out of its own environment at start, so tools, hooks, MCP servers and memory reflection never see it. Rex resumes only programs it trusts: `rex.set("resume.trust.waffle", { command = { "waffle", "-r", rex.match.name } })` in `init.lua`, which `waffle -setup rex` writes.
- **Resuming by hand.** A clean exit prints `waffle -r <session>`. `waffle -r` with no id opens the `/resume` picker for the directory, `waffle -c` continues the latest session there, and `waffle -r last` the latest anywhere.
- **The agent knows it is in Rex** the way Claude Code does. `waffle -setup rex` sets all of it up once, and changes nothing that is already there: the trust rule in `waffle.lua` beside Rex's `init.lua`, loaded with `require("waffle")`; Rex's skill as `~/.waffle/skills/rex/SKILL.md`; and a `SessionStart` hook in `~/.waffle/hooks.json` whose output joins the prompt:

```json
{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "[ -z \"$REX_BLOCK\" ] || rex __internal session-start --agent waffle --feature-session-naming=false 2>/dev/null || true"}]}]}}
```
