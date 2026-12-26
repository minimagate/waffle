# Tool

A named action with a schema and an effect.

```go
type Tool interface {
    Name() string
    Schema() json.RawMessage
    Effect() Effect
    Run(ctx context.Context, input json.RawMessage) Result
}
```

## Effects

The effect is the only thing the [turn](turn.md) and the [guard](guard.md) need to know about a tool.

| Effect | Runs | Guard |
|---|---|---|
| `read` | in parallel with other reads | allowed |
| `write` | alone, in order | allowed inside the repo, judged outside |
| `exec` | alone, in order | rules, trust, judge |
| `agent` | in parallel with reads | allowed; the subagent's own calls are guarded |

## Catalog

| Tool | Does | Effect |
|---|---|---|
| `read` | A file or a line range | read |
| `glob` | Files by pattern | read |
| `grep` | Contents, through `rg` | read |
| `write` | Creates or overwrites a file | write |
| `edit` | Replaces an exact, unique string in a file | write |
| `bash` | A shell command, with a timeout | exec |
| `skill_list` | Every skill's name and description | read |
| `skill_load` | A skill's body by name, with its folder path | read |
| `web_search` | A query to ranked results with excerpts | read |
| `web_fetch` | A URL to clean markdown; with a question, butter's answer from the page instead | read |
| `agent` | Runs an agent by name with a task; returns its final answer | agent |

## Rules

- **Output limit:** past about 30k characters, a result keeps its start and end, with a note of what was cut.
- **bash:** a fresh shell each call; the working directory carries over. `background: true` writes output to a file the model can read; the [turn](turn.md) reports when it finishes.
- **Edit safety:** `edit` and `write` refuse a file not read in this session, or changed on disk since it was read.
- **Snapshots:** `edit` and `write` first record the file's previous state in the [session](session.md).
- **Web search:** Parallel by default, behind a backend interface so Exa can replace it. Choose by testing both on my real queries.
- **Web fetch:** plain HTTP converted to markdown locally; the backend's extract for pages that need JavaScript. With a question, the page never enters the caller's context.

## Config

`[web]`.
