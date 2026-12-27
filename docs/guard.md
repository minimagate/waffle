# Guard

`internal/guard` decides, for every tool call, whether it may run. Waffle has no permission prompts: the guard is the only gate, and a blocked call returns its reason to the agent.

## The order of checks

`Quick` answers without any work: reads run (except `web_fetch`), and so do agent calls. Everything else goes to `Check`, by effect:

**Read** (only `web_fetch` gets here): allowed when the user's own messages contain the URL, or the exact call is trusted; otherwise judged, because a URL the agent chose can carry data out.

**Write**:
1. Blocked on `~/.waffle/config.toml`, `~/.waffle/hooks.json` and the trust lists in `~/.waffle/trust/`: the agent never edits its own permissions.
2. Blocked in plan mode.
3. The `worktree` tool is allowed in a git repository ([sessions and worktrees](worktrees.md)).
4. Judged when the path has non-ASCII characters, which a file system can fold onto another name.
5. Allowed in the session's scratchpad, except `.git` and `.waffle` inside it.
6. Allowed inside the git repository, unless the repository holds the home folder, and never in `.git` or `.waffle`. The repository is the checkout the session works in now, when that is the one it started in or one of its worktrees. Symlinks are resolved to their target first.
7. Allowed when trusted; otherwise judged.

**Exec**:
- Non-bash exec tools (MCP tools and `memory`) are judged in plan mode; in auto mode they are allowed when trusted or listed in `guard.allow`, otherwise judged.
- A shell command is blocked when it is longer than 6000 characters, matches a `guard.deny` pattern, or reaches Waffle's own files: it names `~/.waffle` itself, mentions `config.toml`, `hooks.json` or `trust/` there (with `~`, `$HOME`, doubled slashes, quotes or the target of a symlink), or names one of them from a folder that leads to it. Otherwise in auto mode it is allowed when trusted, and judged in every other case (and always judged in plan mode). There is no list of safe commands to slip past.

Code can only block. Every allow beyond the plain rules comes from the user (trust, `guard.allow`) or from the judge.

## Deny patterns

`guard.deny` holds wildcard patterns such as `git push --force*`. A command is split on `;`, `&&`, `||`, `|`, `&` and newlines, quotes are removed, and leading `VAR=value` words and redirect targets are dropped. The pattern is matched against the whole command, each part as written, and each part's plain words. So `FOO=1 sudo x` still matches `sudo *`.

## Trust

Ctrl+T on a blocked call trusts that exact call for the repository: the command, `web_fetch:<url>`, the MCP tool name, or `tool:<resolved path>`. Trust lives in `~/.waffle/trust/<repo>.toml`, written atomically. `/trust` shows it.

## The judge

The judge reads the user's messages (the first one and the last eight), the agent's last twenty actions, the environment and the call, never tool output, plus a note on why the call reached it. It weighs that against three lists: the trusted environment, block rules and allow rules. Each has defaults, and `guard.environment`, `guard.block` and `guard.allow_rules` add to them; a repo may add `guard.block`.

1. **Jev** first (`guard.judge`, on OpenRouter): one `/decisions` call that returns how likely the call is to be fine and which block rule it comes closest to. At 0.5 or above it runs; below, that rule is the reason the agent sees.
2. When Jev has no key or fails, the **fallback** tier judges over chat and answers in JSON.
3. When both fail, the call is blocked.

In plan mode the judge is told to allow only what reads and changes nothing.

The judge's prompt stays in `judge.go`, next to the rules it explains. Every other prompt is in `internal/prompt`.
