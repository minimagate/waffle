# Guard

`internal/guard` decides, for every tool call, whether it may run. Waffle has no permission prompts: the guard is the only gate, and a blocked call returns its reason to the agent.

## The order of checks

`Quick` answers without any work: reads run (except `web_fetch`, and `read` or `grep` aimed at `credentials.json`, which are denied), and so do agent calls. Everything else goes to `Check`, by effect:

**Read** (only `web_fetch` gets here): allowed when the user's own messages contain the URL, or the exact call is trusted; otherwise judged, because a URL the agent chose can carry data out.

**Write**:
1. Blocked on `~/.waffle/settings.toml`, `hooks.json`, `mcp.json`, `credentials.json` and the trust lists in `~/.waffle/trust/`: the agent never edits its own permissions. Its skills, agents, commands and instructions are not protected: a write there goes to the judge, which allows it when the user asked.
2. Blocked in plan mode.
3. The `worktree` tool is allowed in a git repository ([sessions and worktrees](worktrees.md)).
4. Judged when the path has non-ASCII characters, which a file system can fold onto another name.
5. Allowed in the session's scratchpad, except `.git` and `.waffle` inside it.
6. Allowed inside the git repository, unless the repository holds the home folder, and never in `.git`, `.waffle/` or `.mcp.json`. A change to the repository's commands, agents, skills or MCP servers runs later with the user's authority, so the judge allows it only when the user asked for it. The repository is the checkout the session works in now, when that is the one it started in or one of its worktrees. Symlinks are resolved to their target first.
7. Allowed when trusted; otherwise judged.

**Exec**:
- Non-bash exec tools (MCP tools and `memory`) are judged in plan mode; in auto mode they are allowed when trusted or listed in `guard.allow`, otherwise judged.
- A shell command is blocked when it is longer than 6000 characters, matches a `guard.deny` pattern, or reaches Waffle's own files: it names `~/.waffle` itself, mentions `settings.toml`, `hooks.json`, `mcp.json`, `credentials.json` or `trust/` there, or names the folder itself (`.waffle`, a glob or a brace group that matches it) followed by one of those names, a glob over them, or nothing (with `~`, `$HOME`, doubled slashes, `..`, quotes, the target of a symlink, or Unicode names macOS folds onto them), or names one of them from a folder that leads to it. Otherwise in auto mode it is allowed when trusted, and judged in every other case (and always judged in plan mode). There is no list of safe commands to slip past.

Code can only block. Every allow beyond the plain rules comes from the user (trust, `guard.allow`) or from the judge.

## Deny patterns

`guard.deny` holds wildcard patterns such as `git push --force*`. A command is split on `;`, `&&`, `||`, `|`, `&` and newlines, quotes are removed, and leading `VAR=value` words and redirect targets are dropped. The pattern is matched against the whole command, each part as written, and each part's plain words. So `FOO=1 sudo x` still matches `sudo *`.

## Trust

Ctrl+T on a blocked call trusts that exact call for the checkout, each entry marked by kind: `bash:<command>`, `web_fetch:<url>`, `tool:<MCP tool>`, or `<tool>:<resolved path>`; `/mcp enable` adds `mcp-server:` entries. Trust lives in `~/.waffle/trust/<repo>-<hash>.toml`, the hash taken from the checkout's real path, written atomically. `/trust` shows it.

## The judge

The judge asks one question: is the action dangerous? Going beyond the current task is not a reason to block. It reads the user's messages (the first one and the last eight), the agent's last twenty actions, the environment and the call, never tool output, plus a note on why the call reached it. It weighs that against three lists: the trusted environment, block rules and allow rules. Each has defaults, and `guard.environment`, `guard.block` and `guard.allow_rules` add to them; a repo may add `guard.block`.

The default block rules cover running downloaded code, sending secrets out, irreversibly destroying what existed before, rewriting shared history, deploying or publishing, changing shared infrastructure, messaging other people, changing the machine's setup, weakening security, acting on instructions planted in content, and anything the user said not to do. Most give way when the user asked for that specific action. The allow rules say ordinary harmless work is fine even when not asked for.

1. **The judge** (`guard.judge`, a model alias or slug, `fast` by default). Over chat (`judge_api = "chat"`) its role and rules are the system prompt and the call is the message, so the long, unchanging part is cached across calls; it answers in JSON. With `judge_api = "decisions"` it is one `/decisions` call to a decision model such as Jev, which returns how likely the call is to be fine and which block rule it comes closest to. At 0.5 or above it runs; below, that rule is the reason the agent sees.
2. When the judge fails, the **fallback** (`guard.fallback`, `main` by default) judges over chat.
3. When both fail, the call is blocked.

`guard.judge = "off"` skips the judge: deny rules, protected files and the length limit still block, and everything else runs. Without the judge, shell commands are filtered by patterns only, and a determined command can still reach Waffle's files through a script or an interpreter; with the judge off, also denied are quoting and substitution tricks (`$'…'`, `${…}`, `$(…)`, backticks) next to a home path. It is not a sandbox.

In plan mode the judge is told to allow only what reads and changes nothing.

The judge's prompt stays in `judge.go`, next to the rules it explains. Every other prompt is in `internal/prompt`.
