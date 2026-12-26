# Agent

A model with instructions, tools and skills. The main session is an agent; so is every subagent. One definition, one code path.

## Definition

A markdown file: frontmatter for the setup, body for the instructions.

```markdown
---
name: advisor
description: Second opinion on hard problems, plans and reviews.
model: maple
effort: high
tools: [read, glob, grep, web_search, web_fetch]
skills: []
context: fresh
---
You are a senior engineer giving a second opinion...
```

| Field | Means | Default |
|---|---|---|
| `name` | How I call it: `@name` | required |
| `description` | When the main agent should call it | required |
| `model` | A tier | `caramel` |
| `effort` | Reasoning effort | the model's fact |
| `tools` | The tools it may call | all except `agent` |
| `skills` | Skills loaded into its prompt at start | none |
| `context` | `fresh` or `fork` | `fresh` |

## Built in

- **`waffle`:** the main agent. Its model is the current tier, its tools are all of them, its prompt comes from [knowledge](knowledge.md).
- **`advisor`:** as above.

A file with the same name replaces a built-in one.

## Where

`<skills root>/agents/` and `<repo>/.waffle/agents/`; the repo's wins on the same name, with a warning.

## Prompt of a subagent

Its body, then its `skills`, then the repo's `WAFFLE.md` or `AGENTS.md`. The global `WAFFLE.md` belongs to the main agent only.

## Calling

- I write `@advisor <task>`; the main agent calls the `agent` tool with a name and a task.
- **`fresh`** starts from the subagent's prompt and the task. **`fork`** starts from a copy of the current path, which reuses its cached prefix.
- It runs as its own turn in a child [session](session.md), linked from the parent. Only its final answer returns as the tool result.
- **One level:** a subagent never gets the `agent` tool.
