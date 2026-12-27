# Model

`internal/model` talks to model providers. Everything else sees a `*model.Model` that can `Stream` or `Complete` a `Request`.

## Names

A name is either a **tier** or a **slug**. Tiers are short names in `[tiers]`: `butter` (fast and cheap, used for helper calls), `caramel` (the default) and `maple` (the strongest). A slug is `provider/model-id`, where the provider is a key in `[providers]` with a base URL and a key.

`Registry.Resolve(ctx, name)` turns either into a `Model`. It reads the provider's key once (`key_env`, or `key_cmd` when set), and the provider's model facts once.

## Facts

Facts are what Waffle knows about a model: its context window, reasoning efforts, image input, prices, time-of-day price multipliers, which API it speaks and where it puts reasoning. They come from the provider's `GET /models`, cached for a day in `~/.waffle/cache/models-<provider>.json`, with a stale copy used when the fetch fails. `[models.<id>]` in config overrides effort, context, vision and prices. A model that is not served over Chat Completions is refused; an unknown context window counts as 128k.

`Facts.Cost` prices a usage: the provider's own reported cost when it sends one, otherwise tokens times prices times the multiplier for the current UTC time.

## Streaming

`Model.Stream` posts to `/chat/completions` with `stream: true` and turns each SSE chunk into a `Delta`: text, reasoning, a piece of a tool call, usage or the finish reason.

- Network errors, 429 and 5xx are retried up to three times (four attempts total), waiting longer each time. Other statuses, cancellation and timeouts are not retried.
- `Request.Session` goes out as `x-opencode-session`, which OpenCode Go uses to route a conversation to its prompt cache.
- If no data arrives for two minutes, the stream ends with "stopped sending data".
- If the stream ends without a finish reason, it ends with "stopped before it finished".

An `Accumulator` collects deltas into a `Reply`. Tool call arguments that are not valid JSON get one repair attempt (`RepairJSON`: strip code fences, close open strings and brackets, drop trailing commas). A call that still fails, or one cut off by the output limit, is kept as an error block so the loop can tell the model instead of running it.

`Complete` is `Stream` plus the accumulator, for one-shot helper calls.

## Messages

`Message` and `Block` are the shared vocabulary of the whole app: text, reasoning, tool calls, tool results and images, with a role of user or assistant. `Block.Said()` is true only for what the user typed: not attachments, not `<waffle>` notes from the app. The guard, memory and compaction rely on that line.

Reasoning is sent back only to the model that produced it, tagged with `provider/id`, and only in the field that provider expects.

## Decisions

`Decider` calls a provider's `/decisions` endpoint, which answers structured questions about a state. The guard uses it to ask Jev whether a call may run ([guard](guard.md)).
