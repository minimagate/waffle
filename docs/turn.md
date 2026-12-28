# Turn

`internal/turn` is the engine. A client talks only to `*turn.Engine`: it submits input, reads events and calls commands.

## Opening

`turn.Open(ctx, turn.Setup{...})` wires one engine for one session: the model registry, knowledge, memory, the agent catalog, the guard and its judge, hooks and the MCP hub. It runs the `SessionStart` hooks, builds the main prompt once, restores usage from the session, and collects every warning for the client to show.

| File | Holds |
|---|---|
| `open.go` | `Open`: wiring every part together |
| `engine.go` | The engine's state, input queues, turn start and end |
| `loop.go` | The agent loop and running tool calls |
| `guard.go` | What the guard sees, and overriding a blocked call |
| `tools.go` | The tool set, MCP tools joining, `!` commands |
| `agents.go` | Subagents |
| `compact.go` | Pruning and summarizing when the context fills up |
| `helper.go` | Calls to the `fast` model: session titles, recaps and web page answers |
| `commands.go`, `history.go` | `/init` and user commands; rewind, branch and fork |
| `usage.go` | Tokens and cost |

## Input while it works

- `Submit` starts a turn, or, while one runs, **steers** it: the text joins the next tool results so the model reads it at once.
- `FollowUp` queues a message for when the turn ends.
- `Cancel` stops the turn and hands back what the user typed but the model never read.
- `deliver` is how the app speaks to the agent between turns: a finished background job, a subagent's answer or an allowed blocked call becomes a `<waffle>` note. When idle, it starts a new turn.

## The loop

`runner.loop` serves the main agent and every subagent. Each step:

1. Compact if the last request passed the budget (below).
2. Send the system prompt, the session's messages with the session's context at the top of the first one, and the tool schemas. When the mode changes, a note saying so joins the next message the session saves, once, so the prefix never changes.
3. Stream the reply, emitting text and reasoning deltas, and append it to the session. A stream that drops or stalls is dropped whole and sent again, twice at most, with a `retrying` event; no tool has run yet.
4. No tool calls and the reply is unfinished (nothing said, a tool call that never arrived, or cut off at the output limit): a note asks the model to carry on. A second unfinished reply in a row ends the turn with an error, and so does a refusal or a content filter. This comes before the final steering check, which marks a subagent as ended.
5. No tool calls otherwise: take any steering and go on, or ask the `Stop` hooks (three nudges at most), or end.
6. Tool calls: run them, append the results with any steering, and go on.

Consecutive read and agent calls run in parallel; the rest run in order. Each call goes through `guard.Quick` (reads except `web_fetch`, and agents), else `guard.Check`. A blocked call returns its reason to the model and is kept, so the user can allow it once (ctrl+y) or always (ctrl+t); `Override` then runs it and delivers the result. Three blocks in a row, or twenty in a session, stop the turn and hand over to the user. After three tool steps with no text, a note asks the model to tell the user where it is.

## The prompt cache

Providers cache the longest prefix a request shares with an earlier one, and a cached token costs a fraction of a fresh one: a tenth on Anthropic, a fiftieth on OpenCode Go. So every request extends the previous one byte for byte, and `cache_test.go` holds that line:

- Reasoning stays in the history, since dropping an earlier turn's reasoning would rewrite every message after it. It is cleared only with the old tool outputs a prune clears, where the cache breaks anyway.
- The system prompt and the tools are the same for every session in a checkout and for every spawn of one agent. What is particular to a session (scratchpad, other sessions, memory, `SessionStart` output) or to an agent's run (working directory, date, scratchpad) is an app note at the top of the first message.
- Nothing before the messages changes with time. The system prompt and the session's note are built once when the session starts, and a tool set reads each tool's description and schema once when it is built, so a date or a count in a description cannot reach a later request. `schema_test.go` holds both: a set reads a description once, and no built-in tool carries a date or a time.
- Some providers keep a cache per session key: OpenCode by its `x-opencode-session` header, OpenAI by `prompt_cache_key` (a provider's `session_header` or `cache_key`). The main agent routes as its session, a fork as its parent's session, and every spawn of one agent as the session and the agent's name, so a fork continues on its parent's cache and later spawns reuse the first one's prompt. On Anthropic the request marks its own breakpoints instead ([model](model.md#two-wires)).
- The judge's role and rules are its system prompt and the call is its message, so its calls share a cached prefix too.

Compaction and pruning are the only steps that rewrite earlier messages. Both start only when the context passes its budget, and a prune clears it to 60% of the budget at most, so the cache breaks rarely.

## Subagents

The `agent` tool calls `spawn`. The subagent gets a child session, the tools of its definition minus `agent`, `memory`, `recall` and `worktree`, and a prompt: its own body with the repo instructions, and the environment at the top of its task (`fresh`); or, for a fork, the main prompt, the main tools and the conversation so far, with `prompt.Fork` at the top of its task. A fork's disallowed tools refuse it when called, so it sends exactly the parent's prefix, and an agent with no `model` runs on the parent's current model. It shares the parent's scratchpad, and its edits are snapshotted in the parent session. In the TUI it runs in the background and its answer arrives as a note; headless, the call waits for the answer.

Every agent is a job with an id (`scout-1`), and `jobs` manages it:

- `send` to a running agent puts the message in its inbox, which the loop reads like the main agent's steering: after a step's tool results, or before it would end. The check before ending and the end itself happen under one lock, so a message is never lost between them.
- `send` to a finished agent appends the message to its child session and runs it again, in the background or, headless, waiting for the answer. Runs of one agent never overlap.
- `stop` cancels it. An agent stopped this way does not report back; one the user stops with `/stop` leaves a note for the main agent.
- A subagent's own background commands are its jobs too: their end reaches its inbox, and they stop when it ends.

Child sessions stay open until the engine closes.

## Compaction

The budget is `compact.threshold`, at most 80% of the model's window. When a request passes it:

1. **Prune** first: clear old, long tool outputs (over 1500 bytes, skipping `agent` results) and images before the recent part, if that brings the context under 60% of the budget. The session keeps the originals.
2. Otherwise **summarize**: the compaction model rewrites everything before the most recent quarter of the budget, and memory reflection runs for the main session. The app appends what must stay exact: the user's messages word for word, the files changed and the open checklist.

`/compact` summarizes on demand.

## Usage

Every model call, the judge's included, adds tokens and cost to the engine's usage. The context size is the main agent's last request plus reply (`in + out`). It is saved as a `usage` marker at the end of each turn.
