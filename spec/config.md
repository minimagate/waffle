# Config

TOML, through `BurntSushi/toml`.

- **Global:** `~/.config/waffle/config.toml`.
- **Repo:** optional `<repo>/.waffle/config.toml`, shared with the repo. It can only add `guard.deny` and `guard.block`; never keys, allow rules or trust. Anything else is ignored with a warning.
- **Defaults:** waffle runs with no config file; everything below is the default except the example `environment`, `block` and `allow_rules`.
- **Keys:** from `key_cmd` when set, else `key_env`; never from a file. The default for `go` reads the `opencode-go` Keychain item.
- **Not in config:** the look, animations, greetings and seasons.

```toml
skills = "~/Github/skills"

[tiers]
butter  = "go/hy4-flash"
caramel = "go/deepseek-v4.1-flash"
maple   = "go/kimi-k3.2-flash"

[providers.go]
base_url = "https://opencode.ai/inference/go/openai/v1"
key_env  = "OPENCODE_API_KEY"
key_cmd  = "security find-generic-password -s opencode-go -w"

[models."deepseek-v4.1-flash"]
reasoning_effort = "high"

[guard]
judge       = "go/glm-5.3-flash"
fallback    = "caramel"
allow       = ["git status*", "git diff*", "go test*", "go build*"]
deny        = ["rm -rf /*", "rm -rf ~*", "git push --force*", "sudo *"]
environment = ["github.com/logven: our organization"]
block       = ["Running database migrations against anything but localhost."]
allow_rules = ["Running bin/ci and bin/dev in logven."]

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
