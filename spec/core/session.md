# Session

The append-only tree of what happened. One JSONL file per session, under `~/.local/share/waffle/sessions/`; every entry is written as it happens.

## Entry

```json
{"id": "e7", "parentId": "e6", "time": "...", "kind": "message", "data": {...}}
```

| Kind | Holds |
|---|---|
| `message` | A role and blocks: text, reasoning (tagged with its provider), tool call, tool result, attachment |
| `snapshot` | A file's previous state before an edit; content in `sessions/<id>/snapshots/` |
| `compaction` | A summary standing in for everything before it on this path |
| `marker` | A model switch, a rewind, a link to a child session |

## Path

The active branch: from the current leaf back to the root. A request sends the messages on the path since the last `compaction`.

## Operations

| Operation | Does |
|---|---|
| append | Adds an entry under the current leaf |
| `/tree` | Moves the leaf to any earlier entry; the next append starts a branch, the old one stays |
| `/fork` | Copies the path up to an earlier message into a new session |
| `/rewind` | Restores the snapshots after the last user message, then moves the leaf before it |
| resume | Opens a session at its last active leaf |

Waffle's own block format means sessions never depend on one API's shape.
