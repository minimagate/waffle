# Interface

The TUI client. Mostly Claude Code's look and layout, with a minimal pixel-game touch.

## Inline, not full screen

Finished items print into the terminal's own scrollback; only the live area at the bottom is redrawn. Rex handles scrolling (smooth pixel scrolling), selection, copy and search.

- **Live area,** top to bottom: the item still streaming, the working indicator, the prompt box, the status line.
- Printed items never change. Ctrl+O prints the latest collapsed item again in full.

## Header

Printed once at start:

```
[sprite]  waffle v0.1.0
          caramel · medium effort
          ~/Github/waffle · main
```

- **Sprite:** a pixel waffle, about 10 columns by 3 rows, in half blocks (`▀▄`) and truecolor: two square pixels per cell.
- `waffle` bold, the version dim; tier and effort; directory and branch, dim.
- One greeting line under it, from [delight](delight.md). While the session is empty, the header stays live and can animate.

## Items

- **My message:** a full-width row on a slightly lighter background, with a dim `❯`.
- **The model's text:** markdown through Glamour, code highlighted.
- **Reasoning:** dim, collapsed to one line.
- **Tool call:** tool name, a short summary of the arguments, a spinner that becomes ✓ or ✗; output collapsed to a few lines.
- **Diff** for `edit` and `write`: red and green lines with line numbers.
- **Blocked call:** what and why, with the two override keys.
- **Subagent:** an indented block with live progress; once done, it prints collapsed to its answer.
- **Markers** (compaction, model switch, rewind) and errors: one dim line each.

## Prompt box

- The same lighter background as my messages, one empty padding line above and below, no `❯`.
- Grows with multi-line input; Shift+Enter for a new line.
- Up and Down walk history; Ctrl+R searches it.
- Long pastes show as `[pasted 120 lines]` and are sent in full.
- Completion menus open on `/`, `@` and `&`.
- Queued steering and follow-ups show dim above it until sent.

## Status line

Under the prompt, dim:

```
auto · caramel · ▮▮▮▯▯ 42% · ↑12.4k ↓3.1k · $0.04
```

Mode, tier, context used, tokens in and out, spend; the numbers count up while streaming. Icons are single glyphs: one cell cannot hold a sprite.

## Working indicator

A small animated sprite, a rotating word ("whisking…", "griddling…"), elapsed time and "esc to interrupt".

## Keys

| Key | Does |
|---|---|
| Enter | Sends; while waffle works, queues steering |
| Alt+Enter | While waffle works, queues a follow-up |
| Esc | Cancels the turn |
| Shift+Tab | Switches between auto and plan |
| Ctrl+O | Prints the latest collapsed item in full |

## Other

- **Notification:** an OSC notification when a turn ends and the tab is not focused.
- **Light and dark:** colours adapt to the terminal background.
- **Narrow:** under 60 columns the header drops the sprite and the status line drops items from the right.
