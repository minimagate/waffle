# Config

`internal/config` loads settings, knows where Waffle keeps its files, and installs the default setup.

## Sources

1. **Defaults**: [home/config.toml](../home/config.toml), embedded in the binary, is what `config.Default()` parses: the three tiers on OpenCode Go, Jev on OpenRouter as the judge, caramel as its fallback, butter for compaction and helper calls, Exa for web search, a short deny list (`sudo *`, `rm -rf ~*`, force pushes). The same file is the `config.toml` a first run writes, so the file on disk and the fallback never disagree.
2. **Global**: `~/.waffle/config.toml` (`config.Path`; `WAFFLE_HOME` moves the folder). Maps such as `tiers`, `providers`, `models` and `mcp` merge by key. Lists such as `guard.environment`, `guard.block` and `guard.allow_rules` add to the defaults, while `guard.allow` and `guard.deny` replace them.
3. **Repository**: `<repo>/.waffle/config.toml` may only add `guard.deny` and `guard.block`, so a repository can tighten the guard but never loosen it, and set `worktree.copy`. Any other key is ignored with a warning.

## Sections

| Section | Sets |
|---|---|
| `[tiers]` | Tier name to `provider/model` |
| `[providers.<name>]` | `base_url`, `key_env`, `key_cmd` |
| `[models.<id>]` | Overrides for `reasoning_effort`, `context`, `vision`, `price_in`, `price_out` |
| `[guard]` | `judge`, `fallback`, `allow`, `deny`, `environment`, `block`, `allow_rules` ([guard](guard.md)) |
| `[compact]` | `model` and `threshold` in tokens ([turn](turn.md#compaction)) |
| `[web]` | `key_env`, `key_cmd`: the Exa key, `EXA_API_KEY` by default |
| `[ui]` | `thinking` (lines of reasoning shown, 0 hides it), `recap` (idle minutes, 0 turns it off) |
| `[mcp.<name>]` | A server ([mcp](mcp.md)) |
| `[worktree]` | Repository only: `copy`, the paths a new worktree copies from the main checkout ([sessions and worktrees](worktrees.md)) |

Hooks are not settings: they live beside them in `~/.waffle/hooks.json` ([hooks](hooks.md)). Instructions, skills, agents and commands are files in the same folder ([knowledge](knowledge.md)).

## Keys

`config.Key(env, cmd)` reads a secret. With a `key_cmd`, the command runs first (10 seconds at most) and the variable is the fallback; without one, the variable is used. A provider's key is read the first time one of its models is resolved, then kept for the session.

## Constants

`config.DefaultTier` (caramel) runs the main agent and agents with no model. `config.HelperTier` (butter) answers the small side calls: session titles, recaps, compaction by default, web page questions and memory reflection.
