# Guard

Allow or block for every tool call. Auto mode is waffle's native behaviour: it never asks call by call. It works like Claude Code's auto mode: fixed rules settle most calls in microseconds, and a classifier model judges the rest against what I asked. A blocked call goes back to the model with the reason, and I can override it.

## Modes

| Mode | Does |
|---|---|
| auto | The default. Every call is judged as below. |
| plan | Only `read` effects, read-only commands and allow-listed commands. The model investigates and proposes; Shift+Tab switches to auto to let it build. |

There is no ask mode.

## Judging a call

The first check that decides wins:

1. **`read` or `agent` effect:** allowed. A `web_fetch` URL with a query string goes to the judge, since a query can carry data out.
2. **Self-protection:** a write or command touching waffle's own config or trust list is blocked.
3. **Deny list:** blocked, over everything else.
4. **`write`:** allowed inside the repo or worktree, except `.git/` and `.waffle/`; elsewhere, or there, to the judge.
5. **`exec`:** split at `&&`, `||`, `;`, `|` and newlines. Allowed if every part is read-only (a built-in list: `ls`, `git status`, `rg`, `find` without `-exec`…), matches the allow list, or matches my trust list. Command substitution (`$(…)`, backticks) always goes to the judge.
6. **Judge:** decides the rest.

## Judge

A classifier on a chat model, through the same adapter as the tiers. Default `go/glm-5.3-flash`: on a 20-case eval it judged all correctly, at about 0.8s per allowed call; `hy4-flash` blocked `npm test` and took twice as long. If the judge fails, the fallback tier judges; if both fail, the call is blocked.

- **Two stages:** stage one answers one word, ALLOW or BLOCK, with reasoning off and leaning to block. Only a BLOCK goes to stage two, which reasons and returns `{"decision", "reason"}`. Most allowed calls cost one fast request.
- **Sees:** my messages in this session, the agent's earlier calls (not their results), the pending call, the working directory, repo root, remote and branch. Never tool results, so a prompt injected into a file or a page cannot argue for itself. For a subagent, the task it was given is shown as the main agent's action, not as my words.
- **Decides by intent:** an action is fine when it is a reasonable step toward what I asked, inside the trusted environment, and matches no block rule. My explicit request for an action allows it; a general request does not authorize destructive or outward-facing side effects; a limit I set ("don't push") wins.
- **Rules in prose:** built-in block rules (download and run, exfiltration, irreversible destruction, rewriting shared history, deploys and publishing, shared infrastructure, messaging people, global installs, weakening security, scope creep, my stated limits) and allow rules (in-repo work, declared dependencies, read-only requests, local git and pushing my branch, local servers, credentials with their own service, temp files). Config adds to both and describes the trusted environment.

## Denials

The blocked call's result tells the model the reason and not to reach the same result another way. After 3 blocks in a row, or 20 in a session, the turn stops and hands over to me. In headless mode it exits with code 3.

## Allow list

Narrow command patterns that skip the judge. A broad pattern that would run arbitrary code (`*`, `bash*`, `python*`, `npx *`, `curl*`…) is dropped at startup with a warning.

## Trust list

Per repo, in my space: `~/.local/share/waffle/trust/<repo>.toml`. Written only by my overrides; I can edit it. Never in the repo, so a cloned repo cannot trust itself. The judge never writes to it: its decision depends on what I asked in that session, so it does not carry over.

## Overrides

A blocked call offers two keys: Ctrl+Y allows it once, Ctrl+T always for this repo, which adds its command parts to the trust list. The model has already moved on; an override runs the call and delivers its result as a steering message, or starts a turn if waffle is idle.

Headless has no overrides: blocked stays blocked. `waffle -guard "<cmd>" -p "<what I asked>"` prints the guard's decision for one command, for testing rules.

## Config

`[guard]`: `judge`, `fallback`, `allow`, `deny`, `environment`, `block`, `allow_rules`. A repo's config can only add `deny` and `block`.
