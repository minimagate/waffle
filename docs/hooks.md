# Hooks

`internal/hook` runs the user's own shell commands on turn events. They live in `hooks.json` in the global agents folder (`~/.agents/hooks.json`), in the format Claude Code and Codex use, so one file can serve every harness. A repository's `.agents/hooks.json` is never read, and the guard never lets the agent edit the global one.

```json
{
  "hooks": {
    "SessionStart": [{"matcher": "startup", "hooks": [{"type": "command", "command": "peers", "timeout": 20}]}],
    "PostToolUse": [{"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "f=$(gofmt -l \"$WAFFLE_PATH\"); [ -z \"$f\" ] || { echo \"not formatted: $f\" >&2; exit 2; }"}]}]
  }
}
```

## Events and matchers

| Event | When | The matcher is tested against |
|---|---|---|
| `SessionStart` | Before the main prompt is built | `startup`, or `resume` for a session with messages |
| `PreToolUse` | After the guard allowed a call, before it runs | The tool's name |
| `PostToolUse` | After a call ran | The tool's name |
| `Stop` | When a reply has no tool calls | Nothing |

A matcher is a regular expression that must match the whole name; empty or `*` matches everything. Tool names match both as Waffle has them (`bash`, `edit`) and as Claude Code has them (`Bash`, `Edit`, `Write`, `Read`, `WebFetch`, `TodoWrite`, `Agent`). Other events and handlers that are not `command` are reported as warnings and skipped.

## Running

Each hook runs `sh -c` in the session's working directory, in its own process group, 60 seconds by default (`timeout`, in seconds). The event arrives as JSON on stdin: `hook_event_name`, `session_id`, `transcript_path`, `cwd`, and by event `source`, `tool_name`, `tool_input` (with `file_path` beside `path`), `tool_response`, `tool_failed`, `last_assistant_message`, `stop_hook_active` and `agent` for a subagent's call. `WAFFLE_EVENT`, `WAFFLE_TOOL`, `WAFFLE_PATH` and `WAFFLE_SESSION` are set too. Output is capped at 20,000 characters, and stopping the turn kills the hook.

## What the result means

| Event | Exit 0 | Exit 2, or `{"decision": "block", "reason": …}` |
|---|---|---|
| `SessionStart` | stdout, or `hookSpecificOutput.additionalContext`, joins the main prompt | Ignored |
| `PreToolUse` | The call runs | The call is blocked, with stderr or the reason as why |
| `PostToolUse` | `additionalContext` is appended to the result | stderr or the reason is appended to the result |
| `Stop` | The turn ends | The agent continues with stderr or the reason as feedback, three times at most |

`PreToolUse` also blocks on `hookSpecificOutput.permissionDecision` of `deny`. Any other exit, a timeout or a failure to start shows as a notice and changes nothing.

Hooks run after the guard: a call the guard blocked never reaches `PreToolUse`.
