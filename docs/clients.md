# Clients

A client sends input to the engine and shows what comes back. `internal/client` is the contract; `internal/tui` and headless `-p` implement it.

## The contract

**Input.** `client.Parse` reads a line:

- `!cmd` is a shell command the user runs (`Engine.Bang`); its output joins the conversation as data, not as the user's words.
- `/name` is a built-in command when it is in `client.Commands`, else a user command if one exists.
- `@agent task` at the start asks the agent to send that agent.
- `&path` attaches a file: images as images, text up to 100,000 characters.
- Anything else is a message.

**Events.** The engine sends `client.Event`s on one channel: `turn.start`, `text.delta`, `reasoning.delta`, `tool.start`, `tool.end`, `call.blocked`, `steered`, `agent.start`, `agent.end`, `compacting`, `background.done`, `notice` and `turn.end`. `Agent` and `Child` say which subagent an event comes from. `turn.end` carries how it ended: `done`, `cancelled`, `error` or `blocked`.

`client.Summary` turns a tool call into its one-line label, the same in every client.

## Headless

`waffle -p "task"` (or `-p -` for stdin) runs one turn and prints the final reply on stdout. Blocks and notices go to stderr; `-v` adds every call. Exit codes: 0 done, 1 error, 3 blocked by the guard, 130 cancelled. There is no user to override a block, and subagents run inline.

## The TUI

The TUI is a Bubble Tea program in two parts.

**The transcript** is printed into the terminal's own scrollback and stays there. Each finished item is a `block`, a function from width to text: replies, tool calls with their result, diffs, notes. Blocks are rendered once and printed; on resize, the whole transcript is reprinted at the new width after a short pause. Output is wrapped in synchronized-update escapes so redraws do not flicker.

**The live area** at the bottom is redrawn on every frame: the working line, the paragraph being streamed, running agents, the prompt box and the status line with tier, context and cost. Replies are printed paragraph by paragraph as they complete.

| File | Holds |
|---|---|
| `tui.go` | The program, its state and the update loop |
| `events.go` | Turning engine events into blocks and live state |
| `blocks.go`, `diff.go`, `markdown.go`, `recap.go`, `memory.go` | Rendering each kind of block |
| `transcript.go`, `output.go` | Printing to scrollback and synced output |
| `view.go`, `working.go`, `header.go` | The live area |
| `prompt.go`, `history.go`, `complete.go`, `picker.go` | Typing: keys, history and search, completion of `/`, `@` and `&`, pickers |
| `commands.go` | Built-in commands |
| `layout.go`, `text.go`, `tint.go` | Indents, text helpers, prompt tinting |
| `palette.go`, `theme.go` | Every colour, dark and light, and the styles built from them |

Every colour lives in `palette.go`: neutrals with a faint cool undertone, status, diff, accent, the working shimmer (pure grey), the syntax colours for diffs and the order of agent hues. Every hued colour shares the accent's lightness and saturation in OKLCH, except the diff rose and green; gold and light blue sit slightly brighter so they do not turn mustard or teal. `theme.go` turns the palette into styles and a chroma style; nothing else names a colour.

Marks: `◆` is the user, `➜` (dimmed) an agent reply, `⏺` a tool call or event coloured by its outcome, `✻` the end of a turn. Each running subagent takes the first free hue, warm first (gold, orange, bourbon, then blue, light blue, pink), for its spinner and name shimmer.

Commands that need a fresh process, `/new`, `/resume` and `/fork`, quit the TUI with new arguments, and `cmd/waffle` re-executes itself with them. After five idle minutes (`ui.recap`) the TUI asks the helper tier for a one-line recap of where things stand.
