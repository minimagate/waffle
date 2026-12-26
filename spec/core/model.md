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

Per model, from config, because OpenAI-compatible servers do not report them:

| Fact | Drives |
|---|---|
| `context` | compaction threshold cap |
| `reasoning_effort` | default effort sent with each request |
| `vision` | whether images are sent |
| `price_in`, `price_out` (per million tokens) | session spend |

## Adapter

One: OpenAI-compatible Chat Completions. Covers DeepSeek, OpenRouter, opencode, OpenAI, Ollama, LM Studio and anything else that speaks it.

```go
Stream(ctx, Request) (<-chan Delta, error)
```

`Request` is waffle's own shape (system prompt, messages of blocks, tool schemas, effort); the adapter alone translates it to and from the wire. `Delta` carries text, reasoning, tool-call fragments and usage.

- **Reasoning:** read from `reasoning_content` or `reasoning`. Sent back only to the provider that produced it, and only within the current turn's tool loop; reasoning from earlier turns is dropped, as DeepSeek requires.
- **Tool calls:** arguments that are not valid JSON get a light repair; if that fails, the error becomes the tool result so the model retries.
- **Usage:** from each response's `usage`, streamed when the server supports it.
- **Caching:** open-model hosts cache prompt prefixes automatically; the adapter never reorders or rewrites what came before.

## Config

`[tiers]`, `[providers.*]`, `[models.*]`.
