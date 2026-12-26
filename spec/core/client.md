# Client

The contract between the core and whoever watches it. The TUI and headless mode both implement it; the core never knows which one is there.

## Events

From the [turn](turn.md), on one channel, in order:

| Event | Carries |
|---|---|
| `turn.start` | The agent and the input |
| `text.delta`, `reasoning.delta` | Streamed text |
| `tool.start`, `tool.end` | The call, then its result and status |
| `call.blocked` | The call and the guard's reason |
| `agent.start`, `agent.end` | A subagent's name and child session, then its answer |
| `usage` | Tokens in and out, spend, context used |
| `background.done` | A background command and its output file |
| `turn.end` | How it ended: done, cancelled, error |

## Input

Plain text is a message. Prefixes, only at the start of a word:

| Input | Means |
|---|---|
| `!cmd` | Runs a command myself; its output enters the session as my message |
| `&path` | Attaches a file; an `&` that matches no file stays plain text |
| `@name task` | Calls an agent |
| `/model`, `/compact`, `/tree`, `/fork`, `/rewind` | Commands |

Besides messages, a client sends: cancel, steering, follow-up, mode switch, override.

## Headless

`waffle -p "prompt"` runs one turn and prints the final text; `&path` and `@name` work. No overrides, no delight; a non-zero exit on error.
