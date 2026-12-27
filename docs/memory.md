# Memory

`internal/memory` keeps what Waffle learned across sessions, as plain Markdown the user can edit. `[memory] enabled = false` turns it all off: no notes in the context, no reflection, no `memory` or `recall` tools.

## The files

In `~/.waffle/memory/`:

- `user.md`: notes about the user, one `- ` line each, dated.
- `projects/<repo>.md`: notes about one repository.
- `journal/<repo>.md`: one entry per session: when, the session id, and at most 50 words on what it did and left open. The last 30 are kept.
- `reflected.json`: the last entry each session was reflected at, so nothing is done twice.
- `reflect.log`: errors from background reflection.

A file lock (`.lock`) keeps concurrent Waffles from losing each other's writes, and every file is replaced atomically. At most 40 notes are kept per scope.

## In the prompt

`Memory.Prompt` is part of the session's context, at the top of its first message: the user's notes, the repo's notes and the last three journal entries, newest first, framed so the agent uses them only when they bear on the task. Fresh subagents never see memory; none gets the `memory` or `recall` tools.

## Reflection

The agent does not spend turns keeping memory. When a session in which the user said something ends, or its context is summarized, `cmd/waffle` starts a detached `waffle -reflect <id>`:

1. It also picks up to five earlier sessions in the same folder that ended between an hour and 30 days ago without being reflected at their current leaf.
2. For each, the `fast` model reads the conversation (what the user and agent said and the calls made, never tool output or `!` command output) with the current notes numbered.
3. It answers in JSON: a journal entry, and notes to add or drop by number, per scope.
4. Waffle applies that and marks the session reflected at its current leaf. A session that is later continued is reflected again.

## The memory tool

`memory` is for direct requests: "remember that", "forget that", "that note is wrong". `remember` adds one dated line unless it is already there. `forget` removes the one note containing the text, and `update` rewrites it with the new wording; both refuse when several match. It is an exec call, so the guard judges it: a web page cannot plant a note. `/memory` shows the notes and the latest three journal entries.

## Recall

The prompt holds the notes and the last three journal entries; `recall` reaches the rest. With a query it searches every note, the whole journal and the user's and Waffle's words in the last 200 sessions of this repository, newest first: a text matches when it has at least two thirds of the query's words, and each session shows at most three snippets, eight sessions at most. With no query it lists the latest journal entries and sessions. With a session id from the results it returns that conversation, clipped to 40,000 bytes (and 30,000 bytes by the tool output cap). It reads sessions without opening them for writing, so another running Waffle is never disturbed, and only sessions of this repository are found. It is a read, so the judge does not see it; subagents do not get it.

