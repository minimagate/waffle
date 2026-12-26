# Knowledge and agents

Three packages decide what an agent is told. `internal/knowledge` finds instructions, skills and commands, and assembles the main prompt. `internal/agent` defines the agents. `internal/prompt` holds the words.

## The repository

`knowledge.DetectRepo` asks git for the root, the branch and the `origin` remote. The repo's name is its folder, or the main checkout's folder when this is a worktree, so memory and trust are shared across worktrees. Outside git, the current folder is the repo.

## Instructions

- **Global**: `WAFFLE.md` in the skills root (`~/.waffle` by default).
- **Repository**: `AGENTS.md`, or `CLAUDE.md` when there is no `AGENTS.md`, then `WAFFLE.md` for what is specific to Waffle.

`/waffle` creates `.waffle/` with a commented `config.toml` (`knowledge.Scaffold`), then asks the agent to write `WAFFLE.md` from the code (`prompt.Setup`).

## Skills

A skill is a folder with a `SKILL.md` whose frontmatter has `name` and `description`. Folders are searched under the skills root and in `<repo>/.waffle/skills`, following symlinks:

| Where | Scope | In the prompt |
|---|---|---|
| `<root>/core/` or `<root>/skills/` | core | Listed with its description |
| `<root>/projects/<repo>/` | project | Listed, only in that repo |
| `<repo>/.waffle/skills/` | repo | Listed |
| Any other folder in the root | category | Named only, loaded on demand |

When two skills share a name, project beats repo, repo beats core, and core beats category; the loser is reported as a warning. The agent reads a skill's body with `skill_load`, and `skill_list` searches them all.

## Commands

`<root>/commands/<name>.md` and `<repo>/.waffle/commands/<name>.md` become `/name`. `Expand` swaps the line for the file's body, with `$ARGUMENTS` replaced by the rest of the line, or the rest appended. Built-in commands (`client.Commands`) always win.

## The main prompt

`Knowledge.MainPrompt` builds it once per session, in this order: Waffle's character (`prompt.Waffle`), the environment (folder, repo, git, platform, date, scratchpad), global instructions, listed skills, the names of the other skills, the agents, repository instructions, memory, and the output of `session_start` hooks. `waffle -print-prompt` prints it.

## Agents

`agent.Load` reads `<root>/agents/*.md` and `<repo>/.waffle/agents/*.md`. Frontmatter: `name`, `description` (required), `model` (a tier, slug, or `inherit`; `opus`, `sonnet` and `haiku` map to maple, caramel and butter), `effort`, `tools`, `disallowedTools`, `skills` and `context` (`fresh` or `fork`). Claude Code tool names (including `Task` and `TodoWrite`) map to Waffle's. A repo agent replaces a global one with the same name. `advisor` is built in, and no file may define `waffle`.

A fresh agent's prompt is its body, plus the skills it names, the environment, repository instructions and `prompt.Subagent`. A fork gets the main prompt with `prompt.Fork` appended.

## Prompts

`internal/prompt` holds every prompt but the judge's, so the voice stays the same everywhere:

- `waffle.go`: the main agent's character and the sections for agents, the scratchpad and memory.
- `agents.go`: subagents, forks and the advisor.
- `tasks.go`: the helper calls: session title, recap, reflection, compaction and answering from a web page.
- `setup.go`: the `/waffle` brief.
