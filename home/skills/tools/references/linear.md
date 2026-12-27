# Linear

The main session owns Linear; agents never write to it. If it is disconnected, keep working and report what is pending. Planning, questions and reviews change nothing there.

1. **Start:** when building begins, find the issue from the request, branch or by searching; read it with its comments. None: create one in the owning team and project, with the outcome as title (under 70 characters), the problem and how success looks, the type label and a priority. Assign the user and move it to started. Use its key in the branch name.
2. **Ship:** `KEY: summary` as PR title and `Fixes KEY` in the body (`Part of KEY` when more PRs follow). Move it to review when the PR is ready; the merge closes it.
3. **Other bugs:** search first. Add evidence to a match, or file a confirmed bug in backlog, unassigned: expected, actual, reproduction or `path:line`, impact. Fix it only if it is in scope.

No progress comments. Comment only when blocked on a decision. Only move status forward. Ask before editing someone else's issue, or closing or deleting any.
