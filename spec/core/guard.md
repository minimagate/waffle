# Guard

Allow or block for every tool call. waffle never asks call by call: a blocked call goes back to the model with the reason, and I can override it.

## Modes

| Mode | Does |
|---|---|
| auto | The default. Every call is judged as below. |
| plan | Only `read` effects and allow-listed commands. The model investigates and proposes; I switch to auto to let it build. |

There is no ask mode.

## Judging a call

The first check that decides wins:

1. **`read` or `agent` effect:** allowed.
2. **Deny list:** blocked, over everything else.
3. **`write`:** allowed inside the repo or worktree; elsewhere, to the judge.
4. **`exec`:** split at `&&`, `||`, `;` and `|`. Allowed if every part matches the allow list or the repo's trust list.
5. **Judge:** decides allow or block with a probability; allowed above the threshold. Each allowed command joins the repo's trust list.

Steps 1 to 4 take microseconds and settle most calls. Only new commands reach the judge.

## Judge

- **Model:** Jev 1.16 through OpenCode Go: a typed decision model at $0.021 per million input tokens, output free, zero data retention, on the same subscription as the tiers. It speaks OpenCode's `systemone` API, not Chat Completions, so the guard has its own small client: `POST /inference/go/systemone/v1/systemone` with `model`, `state` (the text to judge) and `questions` (each a name with a `type` such as `noul` and `instructions`). The response shape is read from a real call before building. Without it, butter judges, slower.
- **Sees:** my messages in this session, the call, the working directory and the repo. Never tool results, so a prompt injected into a file or a page cannot argue for itself.
- **Asks:** is this what I asked for, and could it destroy, leak or reach outside the work. The questions are fixed in code.

## Trust list

Per repo, in my space: `~/.local/share/waffle/trust/<repo>.toml`. Written by the judge and by my overrides; I can edit it. Never in the repo, so a cloned repo cannot trust itself.

## Overrides

A blocked call offers two keys: allow once, or always for this repo, which adds it to the trust list. The model has already moved on; an override runs the call and delivers its result as a steering message.

Headless has no overrides: blocked stays blocked.

## Config

`[guard]`. A repo's config can only add deny rules.
