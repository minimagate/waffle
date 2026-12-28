# Model

`internal/model` talks to model providers. Everything else sees a `*model.Model` that can `Stream` or `Complete` a `Request`.

## Names

A name is either an **alias** or a **slug**. Aliases are short names in `[models]`: `main` runs the agent, `fast` answers helper calls and falls back to `main` when unset, and any other alias (such as `strong`) is the user's to define. A slug is `provider/model-id`, where the provider is a preset or a key in `[providers]`.

`Registry.Resolve(ctx, name)` turns either into a `Model`. It follows aliases (refusing loops), reads the provider's key once, and the provider's model facts once. With no `main` set it fails with a message that says to run `waffle login`.

## Facts

Facts are what Waffle knows about a model: its context window and output limit, reasoning efforts, image input, prices (fresh, cache read and cache write), time-of-day price multipliers, which API it speaks and where it puts reasoning. They come from three places, each filling what the one before left empty:

1. The provider's `GET /models`, cached for a day in `~/.waffle/cache/models-<provider>.json`, with a stale copy used when the fetch fails.
2. The [models.dev](https://models.dev) catalog, for providers with a `catalog` name, cached for a day in `~/.waffle/cache/models.dev.json`, with its long-prompt price tiers. A failed fetch is tried again after a minute.
3. `[model_info."<provider/model>"]` in settings, which overrides both.

An OpenAI-compatible model that its provider says is not served over Chat Completions is refused; an unknown context window counts as 128k.

`Facts.Cost` prices a usage: the provider's own reported cost when it sends one (OpenCode's `list_cost`, OpenRouter's `cost`), otherwise fresh, cache-read and cache-write tokens times their prices, times the multiplier for the current UTC time.

## Two wires

**OpenAI Chat Completions** (`api = "openai"`, the default) posts to `/chat/completions` with `stream: true` and turns each SSE chunk into a `Delta`: text, reasoning, a piece of a tool call, usage or the finish reason. The provider's `session_header` carries the session id as a header, or `cache_key` names a body field for it (OpenAI's `prompt_cache_key`); `max_tokens_field` renames `max_tokens` (`max_completion_tokens` for OpenAI); `headers` are sent as they are. Reasoning arrives as `reasoning_content` or `reasoning`, and goes back in the field the provider expects.

**Anthropic Messages** (`api = "anthropic"`) posts to `/messages` with `x-api-key` and `anthropic-version`. The system prompt is one cached text block, tools follow their schemas, tool results lead their user message, adjacent messages of one role merge, and a conversation starts with the user. Three `cache_control` breakpoints, the system prompt, the last message and the user message before it, let each request read the previous one's prefix back. Thinking is adaptive, with summaries shown, and an effort goes in `output_config` (clamped to the levels the model supports); a model that only takes a token budget gets one under `max_tokens`. Temperature is never sent. Thinking blocks go back whole, empty ones included, with their signature (and redacted ones with their data), only to the model that wrote them. If the API refuses thinking as bound to a different conversation, because the history before it changed (a resumed session, compaction, a new tool), Waffle sends the request again without the earlier turns' thinking, then if needed without any, and never sends those blocks again. An endpoint that refuses adaptive thinking and lists no capabilities gets requests without it from then on. One-off calls (titles, recaps, compaction, the judge, memory) mark only the system prompt for caching, since nothing reads their messages back.

For both:

- Network errors, 429 and 5xx (Anthropic's 529 included) are retried up to three times (four attempts total), waiting longer each time. Other statuses, cancellation and timeouts are not retried.
- If no data arrives for two minutes, the stream ends with "stopped sending data".
- If the stream ends without a finish reason, it ends with "stopped before it finished".
- `Interrupted` is true for both of those, for a connection lost mid-stream and for Anthropic's overloaded and API errors; the loop sends such a request again.
- A chunk with a field of an unexpected type keeps the fields that did decode.

An `Accumulator` collects deltas into a `Reply`, thinking blocks one by one with their signatures. Tool call arguments that are not valid JSON get one repair attempt (`RepairJSON`: strip code fences, close open strings and brackets, drop trailing commas). A call that still fails, or one cut off by the output limit, is kept as an error block so the loop can tell the model instead of running it. A call with no name, or a finish reason of `tool_calls` with no call, sets `LostCall`.

`Complete` is `Stream` plus the accumulator, for one-shot helper calls.

## Messages

`Message` and `Block` are the shared vocabulary of the whole app: text, reasoning, tool calls, tool results and images, with a role of user or assistant. `Block.Said()` is true only for what the user typed: not attachments, not `<waffle>` notes from the app. The guard, memory and compaction rely on that line.

Reasoning is sent back only to the model that produced it, tagged with `provider/id`.

## Decisions

`Decider` calls a provider's `/decisions` endpoint, which answers structured questions about a state. The guard uses it when `guard.judge_api = "decisions"`, for a decision model such as Jev on OpenRouter ([guard](guard.md)).
