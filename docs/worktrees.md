# Sessions and worktrees

Several Waffle sessions can work in one repository at once. Each one says where it works, so the others can see it, and a session that would get in another's way moves into a worktree of its own.

## Live sessions

`internal/live` keeps one record per running session in the main checkout's `.waffle/active/` (outside git, in `~/.waffle/active/`). Sessions in the repository's worktrees use the same folder, because `git rev-parse --git-common-dir` leads every checkout back to the main one.

`<id>.json` holds the session's id, title, pid, the checkout it works in and its branch, whether it is working or idle, what it is doing now, and the files it has edited. The engine rewrites it when a turn starts or ends, before each tool runs, after `bash` or `worktree` may have moved it, when the session gets its title, and on every edit, through the snapshot taken before each write.

The session holds an exclusive `flock` on `<id>.lock` while it runs. A reader that can take that lock knows the session is gone, even after a crash or `kill -9`, and deletes both files. Closing the engine deletes them too.

Waffle adds `/.waffle/active/` and `/.waffle/worktrees/` to the repository's `.git/info/exclude`, so neither shows in git, and nothing is added to the files the repository tracks.

## What the agent sees

- At the start, the session's context gets a `<sessions>` section: the rule below and what the `sessions` tool printed then.
- The `sessions` tool gives the fresh view: where the agent works, every other live session with its checkout, branch, state and edited files, the checkout's uncommitted changes with who made each one, and the repository's worktrees with who uses them.
- When `write` or `edit` touches a file another live session edited, the result ends with a note naming that session.

The rule: before the first edit, call `sessions`. If another live session works in the same checkout, or the checkout has uncommitted changes the agent did not make, enter a worktree. Otherwise stay and branch as the repository's conventions say.

## Worktrees

`internal/worktree` keeps them in the main checkout's `.waffle/worktrees/<name>`, with `/` in the name turned into `-`. The `worktree` tool, like Claude Code's EnterWorktree and ExitWorktree, has two actions:

- `enter` creates the worktree on a new branch named after it, from the default branch (`origin/HEAD`, else `main` or `master`) after fetching it for at most 20 seconds, and moves the session's working directory into it. An existing branch is checked out instead, and an existing worktree is simply entered, unless another live session works there. It copies the paths in the repository's `worktree.copy`, such as `.env`, from the main checkout. It runs no setup command: the agent runs the project's setup through the guard like any other command.
- `exit` moves back to the main checkout. With `remove`, it also deletes the worktree, which must have no uncommitted changes, and its branch when that is merged.

Moving into a worktree changes what follows the working directory: the guard treats the worktree as the repository (`.waffle` and `.git` inside it stay protected), relative paths and shell commands start there, and subagents start there. A `worktree` marker in the session log holds the folder, so a resumed session returns to it while it still exists. The prompt keeps the repository's instructions, skills and agents from where the session started.

Subagents cannot enter or leave worktrees; they work where the main agent is.

When a session starts, it removes worktrees whose branch is merged into the default branch (or whose upstream is gone), that have no uncommitted changes, no live session in them, and are more than an hour old. Their branches are deleted only when merged.

`glob` skips `.waffle/worktrees/`, and ripgrep skips hidden folders, so searches in the main checkout do not return the worktrees' copies.
