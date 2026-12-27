# Config

`internal/config` loads settings, knows where Waffle keeps its files, installs the first `settings.toml`, and keeps credentials.

## Sources

1. **Defaults**: [home/settings.toml](../home/settings.toml), embedded in the binary, is what `config.Default()` parses, on top of the provider presets in `presets.go`. It sets no model: a clean slate has none until `waffle login` or the user sets `models.main`. The judge is `fast` over chat with `main` as fallback, compaction runs on `fast`, memory, titles and session coordination are on, and a short deny list (`sudo *`, `rm -rf ~*`, force pushes) applies. The same file is the `settings.toml` a first run writes, so the file on disk and the fallback never disagree.
2. **Global**: `~/.waffle/settings.toml` (`config.Path`; `WAFFLE_HOME` moves the folder). Maps such as `models`, `providers`, `model_info` and `mcp` merge by key, and a provider section merges field by field over its preset. Lists such as `guard.environment`, `guard.block` and `guard.allow_rules` add to the defaults, while `guard.allow`, `guard.deny` and `tools.disabled` replace them. `~/.waffle/mcp.json` adds servers in the standard `mcpServers` format; a name in settings wins.
A `~/.waffle/config.toml` from Waffle 1.x, with no `settings.toml` beside it, is moved on the next start: `[tiers]` becomes `[models]` (`caramel` is `main`, `butter` `fast`, `maple` `strong`), `[models."id"]` becomes `[model_info."id"]`, OpenCode providers get their session header, a judge gets `judge_api = "decisions"` (1.x judges were decision models), every comment stays, and the old file is kept as `config.toml.1x`. A session saved with a tier name resumes on the matching alias.

3. **Repository**: `<repo>/.waffle/settings.toml` may only add `guard.deny` and `guard.block`, so a repository can tighten the guard but never loosen it, and set `worktree.copy`. Any other key is ignored with a warning. A repository's `.waffle/config.toml` from Waffle 1.x still applies its guard rules, with a warning to rename it. `<repo>/.mcp.json` adds servers marked as the repository's: they start only after `/mcp enable <name>`.

## Sections

| Section | Sets |
|---|---|
| `[models]` | Alias to `provider/model`: `main`, `fast` (falls back to `main`) and any other |
| `[providers.<name>]` | `api` (`openai` or `anthropic`), `base_url`, `key_env`, `key_cmd`, `headers`, `session_header`, `cache_key`, `max_tokens_field`, `catalog` |
| `[model_info."<provider/model>"]` | Overrides for `reasoning_effort`, `context`, `output`, `vision`, `price_in`, `price_out`, `price_cache_read`, `price_cache_write` |
| `[guard]` | `judge`, `judge_api`, `fallback`, `allow`, `deny`, `environment`, `block`, `allow_rules` ([guard](guard.md)) |
| `[compact]` | `model` and `threshold` in tokens ([turn](turn.md#compaction)) |
| `[web]` | `provider` (`exa`, `brave`, `tavily`, or empty for the first with a key), `key_env`, `key_cmd` |
| `[memory]` | `enabled` ([memory](memory.md)) |
| `[sessions]` | `coordinate`: sessions see each other and move into worktrees ([sessions and worktrees](worktrees.md)) |
| `[tools]` | `disabled`: built-in tools to leave out |
| `[ui]` | `thinking` (lines of reasoning shown, 0 hides it), `recap` (idle minutes, 0 turns it off), `titles` |
| `[mcp.<name>]` | A server ([mcp](mcp.md)) |
| `[worktree]` | Repository only: `copy`, the paths a new worktree copies from the main checkout |

Hooks are not settings: they live beside them in `~/.waffle/hooks.json` ([hooks](hooks.md)). Instructions, skills, agents and commands are files in the same folder ([knowledge](knowledge.md)).

## Presets

`anthropic` (`api = "anthropic"`), `openai` (sends the session as `prompt_cache_key` and `max_completion_tokens`), `openrouter`, `gemini` (its OpenAI-compatible endpoint), `deepseek`, `groq`, `mistral`, `xai`, `opencode` and `opencode-go` (both send `x-opencode-session`), and `ollama` and `lmstudio` on localhost with no key. `catalog` names the provider in the models.dev catalog, which fills context windows, prices and image input that the provider's `/models` does not report.

## Keys and credentials

`config.Key(name, env, cmd)` reads a secret: a key stored under `name` in `~/.waffle/credentials.json` first (`provider:<name>`, `web:<name>`), then `key_cmd` (10 seconds at most), then the variable. A provider with neither `key_env` nor `key_cmd` needs no key. A provider's key is read the first time one of its models is resolved, then kept for the session.

`credentials.json` is mode 0600, written atomically under a file lock, and holds provider and search keys from `waffle login` and MCP OAuth tokens. The guard never lets the agent read or change it.

`config.SetModel` sets one alias in the `[models]` section of `settings.toml` in place, keeping every comment; `waffle login` uses it.

## Constants

`config.MainModel` (`main`) runs the main agent and agents with no model. `config.FastModel` (`fast`) answers the small side calls: session titles, recaps, compaction by default, web page questions, memory reflection and the judge.
