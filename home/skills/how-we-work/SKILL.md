---
name: how-we-work
description: Entry point for all coding work - build, fix, plan, debug, structure, reviews, review comments, orchestration, "where are we?". Load it first.
---

# How we work

Think together, then hand off: the problem and the solution are settled with the user, the implementation is yours. The user sets goal and scope. Explicit instructions beat this file; verified project facts beat its defaults.

## Start

1. Read the git state and the repository's instructions.
2. **Peers:** call `sessions` and follow its worktree rule. Never take a port, branch or database another session uses.
3. Load every skill whose row matches in [Skills by context](#skills-by-context). Look again whenever the task or the files you touch change.
4. Get the context the repository asks for, then open the code. A search hit is not context.
5. The repository names a Linear team: follow [Linear](../tools/references/linear.md).

"Where are we?": read-only. One line per started or in-review issue, open PR and local branch; end with what to pick next.

## Skills by context

From general to specific. Load every row that matches.

| | When | Load |
|---|---|---|
| **Workflow** | Big, unclear or structural work | [Plan](#plan) and [structural decisions](#structural-decisions), below |
| | "Ship", "open the PR" | [deliver](../deliver/SKILL.md) |
| | The user asks for a review, or to act on review comments | [reviewer](references/agents.md#reviewer) |
| **The work** | Anything visible changes | [design](../design/SKILL.md) |
| | Touching `.rb`, `.erb`, `.astro`, `.css`, Stimulus or page scripts | [stack](../stack/SKILL.md), then its page for each technology touched |
| **Tools** | A Linear issue to read, file or move | [tools](../tools/SKILL.md), then its page for each tool touched |
| | "Orchestrate", "with an advisor", an architecture spanning many files and surfaces | [agents](references/agents.md) |
| | A large codebase, and finding what owns the work would take more than ten files | the [scout](references/agents.md#scout) agent, before reading on your own |
| | A bug whose cause is not obvious | [debugging](references/debugging.md) |
| | Research or deep research on the web | the [researcher](references/agents.md#researcher) agent |
| **The setup** | Changing skills, agents or instructions in `~/.waffle` or a repository's `.waffle/`, or a skill misbehaved | [edit-skills](../edit-skills/SKILL.md) |

## How far to go alone

| The user says | You |
|---|---|
| Nothing special | Small and clear: build. Big, unclear or [structural](#structural-decisions): [think it through together](#plan), then build on "go" |
| "Let's plan it together" | The same, whatever the size |
| "Autonomous", "work on it by yourself", "don't stop", or the like | [Work alone](#working-alone): never stop to ask until it is done |
| "Prototype", "try" | Build the smallest working thing now, no plan |

Send agents, [fresh by default](references/agents.md), only to orchestrate, for a requested review, to [gather context](references/agents.md#scout), or as the [advisor](references/agents.md#advisor) allows. Never switch your own model; say when a task needs a stronger one.

## Plan

A conversation, not a document to approve.

1. Read owners, callers, tests and the closest earlier work. Facts are your job; decisions are the user's.
2. **Problem first.** Say in your own words who has it, what goes wrong today and what better looks like. Question the request if it treats a symptom. Agree on this before discussing solutions.
3. **Then the solution.** Offer your idea and its main trade-off. Ask every open decision that does not depend on another in one numbered round, each with your recommended answer. Repeat until nothing is silently assumed.
4. **Hand off.** When nothing is vague, state in a few lines the problem, the outcome, how it is checked, the slices in order, the risks. "Go" hands you the implementation: build it to the end, and come back only if what you find changes the problem or the solution.

### Working alone

Settle the same points yourself, build, verify, and end the turn only when the whole task is done.

- **Never stop to ask,** check in or offer options. Take the choice you would have recommended, prefer one that is easy to undo, and note it.
- **Blocked on one part:** try another way, then finish everything else.
- **A step that needs the user's permission** is not yours to take: leave it ready, carry on, and list it at the end.
- **Report once:** what is done and checked, the choices you made, what is left for the user.

## Structural decisions

A change is structural when it touches who owns state, what persists between runs, data models, public contracts, permissions or subsystem boundaries. Before deciding:

1. Read how the area got here: `git log --oneline -30 -- <paths>`, `git log -S <symbol>`, the PRs behind the key lines, recorded decisions.
2. Extend that history: grow the existing owner or mirror its closest sibling. Signs of a patch: a parallel layer, a flag for one caller, the same state kept twice, a one-off name.
3. Never override a recorded decision silently: quote it and propose replacing it.
4. Record the choice where the repository keeps decisions, else in the commit body.

## Build

1. Define done as something observable: a test, an output, a screen. Run the narrowest check first, to know what was already red.
2. Thinnest end-to-end path first, then one small slice at a time, each checked before the next. Commit green slices when commits are authorized.
3. Read the real output, not only the exit code. A test that fails, then passes on rerun, is a finding.
4. Bugs: reproduce, find the cause, fix it there, watch the reproduction pass.
5. Stuck after two attempts: stop, reread the evidence and change approach.
6. Done means a check run after the last change. Say what ran and what did not.

## Hard rules

1. **No attribution** to models or tools in commits, PRs, issues or code.
2. **No comments in code.** Names explain; reasons go in commit bodies.
3. **No UI or DOM tests:** nothing asserting markup, rendered text, classes, components or snapshots; no system, Capybara or Playwright tests. Check UI in the browser.
4. **Every PR opens as a draft.**
5. **Reviews only on request.** Never start or offer one.
6. **Servers run as background commands,** one each, on a port no other session uses. Stop every server you started; never stop one you did not.
7. **Run long commands in the background** and keep working meanwhile. Only quick reads and edits run in the foreground. Wait on a condition with a timeout, never a fixed sleep, and read every result before you call the work done.
8. **Leave the user's window alone:** never open splits or extra terminals in it; a browser or app preview opens in its own window.

## Principles

- **Precedent first:** do it as the closest existing feature does. Diverge only for a stated reason.
- **Simple wins:** the least code that meets the request. No speculative options, no layer with one caller. New dependencies need approval.
- **Scope holds:** every edit serves the request. Keep the user's work.
- **Spend few tokens:** search, then read ranges. Run noisy commands through this skill's [`scripts/quiet`](scripts/quiet) `<cmd>`, which keeps the full log and prints errors and the tail. Batch independent calls.
