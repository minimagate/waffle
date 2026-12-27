---
name: deliver
description: Deliver work - "ship", "ship it", "open the PR". Verify, commit, open a draft PR without attribution, mark it ready, link the issue.
---

# Ship

"Ship" authorizes commit, branch, push and PR. Merging, force-pushing, rewriting history, skipping hooks and shipping with red checks each need the user's explicit yes. Repository conventions apply on top.

1. **Verify:** relevant tests, lint and the asset build; one full user path in the browser for UI.
2. **Commit** off the default branch, one concern per commit, staging explicit paths and reading the staged diff. The subject says what; the body says why, only when the diff does not.
3. **Draft PR:** `gh pr create --draft`, title under 70 characters. Body: what changes and why in a short paragraph, screenshots of visible changes, one honest line of check results. With a Linear issue, its key and link as in [Linear](../tools/references/linear.md).
4. **Review** only if the user asked: the [reviewer](../how-we-work/references/agents.md#reviewer).
5. **Ready:** watch the checks in the background (`gh pr checks <n> --watch --fail-fast`) and read a failure's log before fixing it. Green: `gh pr ready <n>` and move the issue to review. Prototypes, and PRs the user wants as drafts, stay drafts.

Report the PR link, the checks and what was not checked.
