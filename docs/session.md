# Session

`internal/session` keeps the log of everything that happened. It is the only state that lasts between runs, apart from memory and trust.

## The file

A session is `sessions/<id>.jsonl`, one JSON entry per line, only ever appended. The id is the start time plus a random suffix. Each entry has an id (`e0`, `e1`, …), a parent id, a time, a kind and its data:

| Kind | Holds |
|---|---|
| `message` | One `model.Message`; a reply also keeps the provider's finish reason |
| `snapshot` | A file's content before the agent changed it |
| `compaction` | A summary that replaces everything before `keptFrom` |
| `prune` | Old tool outputs before an entry are cleared |
| `marker` | A fact about the session, by type: `start` (the meta), `title`, `model`, `mode`, `usage`, `agent`, `rewind`, `branch`, `fork`, `worktree`, `error` (what ended a turn) |

`LastMarker(kind, fallback)` reads the latest marker of a type. That is how `-c` restores the model and plan mode, and how usage survives a restart.

## The tree

Parents make the log a tree, and the **leaf** is the last entry appended. The conversation is the path from the root to the leaf. Going back never deletes anything: it appends a marker under an earlier entry, and that becomes the new leaf.

- `/tree` (`Branch`) continues from before an earlier message. The old branch stays in the file.
- `/rewind` (`Rewind`) restores every file changed since the last user message from its snapshot, deletes files the agent created, and branches before that message.
- `/fork` (`Fork`) copies the path up to before a message (messages, compactions and prunes) into a new session.

`UserTree` lists the user's messages across all branches for the picker.

## What the model sees

`View()` walks the path and notes where the last compaction starts (`Start`) and up to where outputs are pruned (`Pruned`). `View.Messages()` builds the model's messages from it: the summary first, then every message, with pruned tool outputs cut to a short stub. It then repairs the shape: a tool call with no result gets "Cancelled before it ran", a result without its call is dropped, and adjacent user messages are merged. A crash in the middle of a turn still gives a valid conversation.

`Render` turns messages into plain text for the helper models (compaction, recap, reflection), with tool output clipped or left out.

## The session folder

`Folder()` is `sessions/<id>/`:

- `scratch/`: the scratchpad, where the agent and its subagents write freely.
- `snapshots/`: file contents saved before each write or edit.
- `background/`: the output of background shell commands.

A subagent gets its own session file with `Meta.Parent` set, and shares the parent's scratchpad and snapshots, so `/rewind` also undoes what the subagent changed.
