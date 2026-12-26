# Model

Where thinking comes from: a tier pointing at an endpoint and a model id, with known facts.

## Tiers

The three names I pick from. `/model` switches the main agent between them; history is kept.

| Tier | Level | Default use |
|---|---|---|
| `butter` | fast, cheap | compaction, the judge's fallback, `web_fetch` answers, titles |
| `caramel` | balanced | the main agent |
| `maple` | strongest | the `advisor` agent |

A tier points at a slug, `<provider>/<model id>`: the first segment picks the provider, the rest is sent as the model id.

## Facts

Per model. Read from the provider's models endpoint when it reports them, as OpenCode Go does (`/v1/models` gives context, prices, effort levels, image input, reasoning field), cached for a day; `[models.*]` in config only fills gaps or overrides:

| Fact | Drives |
|---|---|
| `context` | compaction threshold cap |
| `reasoning_effort` | default effort sent with each request |
| `vision` | whether images are sent |
| `price_in`, `price_out` (per million tokens), peak multipliers | session spend |

## Adapter

One: OpenAI-compatible Chat Completions. Covers OpenCode Go, DeepSeek, OpenRouter, Ollama, LM Studio and anything else that speaks it. A model that a provider serves only through another API (Responses, Messages) cannot be a tier.

```go
Stream(ctx, Request) (<-chan Delta, error)
```

`Request` is waffle's own shape (system prompt, messages of blocks, tool schemas, effort); the adapter alone translates it to and from the wire. `Delta` carries text, reasoning, tool-call fragments and usage.

- **Reasoning:** read from `reasoning_content` or `reasoning`. Sent back only to the provider that produced it, and only within the current turn's tool loop; reasoning from earlier turns is dropped, as DeepSeek requires.
- **Tool calls:** arguments that are not valid JSON get a light repair; if that fails, the error becomes the tool result so the model retries.
- **Usage:** from each response's `usage`, streamed when the server supports it.
- **Headers:** `User-Agent: waffle/<version>` on every request, and `x-opencode-session: <session id>` for OpenCode Go, one stable id per session, which it requires for routing and prompt caching.
- **Caching:** open-model hosts cache prompt prefixes automatically; the adapter never reorders or rewrites what came before.

## Config

`[tiers]`, `[providers.*]`, `[models.*]`.
