# Config

`internal/config` loads settings and knows where Waffle keeps its files. Everything is optional: `config.Default()` is a working setup.

## Sources

1. **Defaults** in code: the three tiers on OpenCode Go, Jev on OpenRouter as the judge, caramel as its fallback, butter for compaction and helper calls, Parallel for web search, a short deny list (`sudo *`, `rm -rf ~*`, force pushes).
2. **Global**: `~/.config/waffle/config.toml` (or `$XDG_CONFIG_HOME/waffle/`). Maps such as `tiers`, `providers`, `models` and `mcp` merge by key. Lists such as `guard.environment`, `guard.block` and `guard.allow_rules` add to the defaults, while `guard.allow` and `guard.deny` replace them.
3. **Repository**: `<repo>/.agents/waffle.toml` may only add `guard.deny` and `guard.block`, so a repository can tighten the guard but never loosen it. Any other key is ignored with a warning.

## Sections

| Section | Sets |
|---|---|
| `agents` | The global agents folder, `~/.agents` by default ([knowledge](knowledge.md)) |
| `[tiers]` | Tier name to `provider/model` |
| `[providers.<name>]` | `base_url`, `key_env`, `key_cmd` |
| `[models.<id>]` | Overrides for `reasoning_effort`, `context`, `vision`, `price_in`, `price_out` |
| `[guard]` | `judge`, `fallback`, `allow`, `deny`, `environment`, `block`, `allow_rules` ([guard](guard.md)) |
| `[compact]` | `model` and `threshold` in tokens ([turn](turn.md#compaction)) |
| `[web]` | `search` (`parallel` or `exa`), `key_env`, `key_cmd` |
| `[ui]` | `thinking` (lines of reasoning shown, 0 hides it), `recap` (idle minutes, 0 turns it off) |
| `[mcp.<name>]` | A server ([mcp](mcp.md)) |

Hooks are not settings: they live in `hooks.json` in the agents folder ([hooks](hooks.md)). An old `skills` key or `[[hooks]]` table is ignored with a warning that says where it moved.

## Keys

`config.Key(env, cmd)` reads a secret. With a `key_cmd`, the command runs first (10 seconds at most) and the variable is the fallback; without one, the variable is used. A provider's key is read the first time one of its models is resolved, then kept for the session.

## Constants

`config.DefaultTier` (caramel) runs the main agent and agents with no model. `config.HelperTier` (butter) answers the small side calls: session titles, recaps, compaction by default, web page questions and memory reflection.
