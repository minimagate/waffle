# Hooks

`internal/hook` runs the user's own shell commands on turn events. Hooks come only from the global config, never from a repository.

```toml
[[hooks]]
event = "after_tool"
tools = ["edit", "write"]   # glob patterns on the tool name; empty means all
command = "gofmt -l \"$WAFFLE_PATH\""
timeout = 60                # seconds, 60 by default
```

## Running

Each hook runs `sh -c` in the session's working directory, in its own process group, with the event as JSON on stdin (`event`, `session`, `cwd`, `agent`, `tool`, `args`, `result`, `failed`, `reply`) and `WAFFLE_EVENT`, `WAFFLE_TOOL`, `WAFFLE_PATH` and `WAFFLE_SESSION` set. Output is capped at 20,000 characters. Stopping the turn kills the hook.

## What the exit code means

| Event | Exit 0 | Exit 2 |
|---|---|---|
| `session_start` | Output joins the main prompt | Ignored |
| `before_tool` | The call runs | The call is blocked, with the output as the reason |
| `after_tool` | Nothing | The output is appended to the tool result |
| `turn_end` | The turn ends | The agent continues with the output as feedback, three times at most |

Any other exit, a timeout or a failure to start shows as a notice and changes nothing.

Hooks run after the guard: a call the guard blocked never reaches `before_tool`.
