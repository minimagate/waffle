# Config

TOML, through `BurntSushi/toml`.

- **Global:** `~/.config/waffle/config.toml`.
- **Repo:** optional `<repo>/.waffle/config.toml`, shared with the repo. It can only add deny rules and tighten; never keys, allow rules or trust.
- **Keys:** from `key_env` or `key_cmd`, never from a file.
- **Not in config:** the look, animations, greetings and seasons.

```toml
skills = "~/Github/skills"

[tiers]
butter  = "go/hy4-flash"
caramel = "go/deepseek-v4.1-flash"
maple   = "go/kimi-k3.2-flash"

[providers.go]
base_url = "https://opencode.ai/inference/go/openai/v1"
key_cmd  = "security find-generic-password -s opencode-go -w"

[models."deepseek-v4.1-flash"]
reasoning_effort = "high"

[guard]
judge     = "go/jev-1.16"
fallback  = "butter"
threshold = 0.9
allow     = ["git status*", "git diff*", "go test*", "go build*"]
deny      = ["rm -rf /*", "rm -rf ~*", "git push --force*", "sudo *"]

[compact]
model     = "butter"
threshold = 400000

[web]
search  = "parallel"
key_env = "PARALLEL_API_KEY"
```

Context, prices and image support come from OpenCode Go's models endpoint; `[models.*]` only overrides.

| Section | Concept |
|---|---|
| `[tiers]`, `[providers.*]`, `[models.*]` | [Model](core/model.md) |
| `skills` | [Knowledge](core/knowledge.md) |
| `[guard]` | [Guard](core/guard.md) |
| `[compact]` | [Turn](core/turn.md) |
| `[web]` | [Tool](core/tool.md) |
