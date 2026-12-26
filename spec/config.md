# Config

TOML, through `BurntSushi/toml`.

- **Global:** `~/.config/waffle/config.toml`.
- **Repo:** optional `<repo>/.waffle/config.toml`, shared with the repo. It can only add deny rules and tighten; never keys, allow rules or trust.
- **Keys:** from `key_env` or `key_cmd`, never from a file.
- **Not in config:** the look, animations, greetings and seasons.

```toml
skills = "~/Github/skills"

[tiers]
butter  = "openrouter/<fast open model>"
caramel = "deepseek/<deepseek chat model>"
maple   = "openrouter/<strongest open model>"

[providers.deepseek]
base_url = "https://api.deepseek.com"
key_cmd  = "security find-generic-password -s deepseek -w"

[providers.openrouter]
base_url = "https://openrouter.ai/api/v1"
key_env  = "OPENROUTER_API_KEY"

[models."<deepseek chat model>"]
context          = 128000
reasoning_effort = "medium"
vision           = false
price_in         = 0.28
price_out        = 0.42

[guard]
judge     = "openrouter/<jev model>"
fallback  = "butter"
threshold = 0.9
allow     = ["git status*", "git diff*", "go test*", "go build*"]
deny      = ["rm -rf /*", "rm -rf ~*", "git push --force*", "sudo *"]

[compact]
model     = "butter"
threshold = 100000

[web]
search  = "parallel"
key_env = "PARALLEL_API_KEY"
```

Slugs and prices are placeholders until I pick the models.

| Section | Concept |
|---|---|
| `[tiers]`, `[providers.*]`, `[models.*]` | [Model](core/model.md) |
| `skills` | [Knowledge](core/knowledge.md) |
| `[guard]` | [Guard](core/guard.md) |
| `[compact]` | [Turn](core/turn.md) |
| `[web]` | [Tool](core/tool.md) |
