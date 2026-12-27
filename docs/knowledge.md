# Knowledge and agents

Three packages decide what an agent is told. `internal/knowledge` finds instructions, skills and commands, and assembles the main prompt. `internal/agent` defines the agents. `internal/prompt` holds the words.

## The repository

`knowledge.DetectRepo` asks git for the root, the branch and the `origin` remote. The repo's name is its folder, or the main checkout's folder when this is a worktree, so memory and trust are shared across worktrees. Outside git, the current folder is the repo.

## The agents folders

Waffle reads the layout other harnesses share, so one folder serves them all. The global folder is `agents` in the config, `~/.agents` by default; a repository has `<repo>/.agents/`. When the repository is the global folder itself, it is read once, as global.

| Path | Global | Repository |
|---|---|---|
| Instructions | `WAFFLE.md`, else `AGENTS.md` | `WAFFLE.md`, else `AGENTS.md`, else `CLAUDE.md`, at the root |
| `skills/<name>/SKILL.md` | Skills | Skills, which win over global ones |
| `agents/<name>.md` | Agents | Agents, which replace global ones |
| `commands/<name>.md` | Commands | Commands, which replace global ones |
| `hooks.json` | Hooks ([hooks](hooks.md)) | Never read |
| `waffle.toml` | | Guard rules ([config](config.md)) |

Only one instructions file is read in each place: `WAFFLE.md` is how a folder says something to Waffle alone.

`/waffle` creates `.agents/` with a commented `waffle.toml` (`knowledge.Scaffold`), then asks the agent to write `AGENTS.md` from the code, or to improve the `WAFFLE.md` or `AGENTS.md` already there (`prompt.Setup`).

## Skills

A skill is a folder with a `SKILL.md` whose frontmatter has `name` and `description`, one level down in `skills/`, and the folder may be a symlink. Every skill is listed in the prompt with its description. When two share a name, the repository's wins and the other is reported as a warning. The agent reads a skill's body with `skill_load`, and `skill_list` searches them all.

## Commands

`commands/<name>.md` become `/name`. `Expand` swaps the line for the file's body, with `$ARGUMENTS` replaced by the rest of the line, or the rest appended. Built-in commands (`client.Commands`) always win.

## The main prompt

`Knowledge.MainPrompt` builds it once per session, in this order: Waffle's character (`prompt.Waffle`), the environment (folder, repo, git, platform, date, scratchpad), global instructions, the skills, the agents, repository instructions, memory, and the output of `SessionStart` hooks. `waffle -print-prompt` prints it.

## Agents

`agent.Load` reads `agents/*.md` in both folders. Frontmatter: `name`, `description` (required), `model` (a tier, slug, or `inherit`; `opus`, `sonnet` and `haiku` map to maple, caramel and butter), `effort`, `tools`, `disallowedTools`, `skills` and `context` (`fresh` or `fork`). Claude Code tool names (including `Task` and `TodoWrite`) map to Waffle's (`tool.FromStandard`). A repo agent replaces a global one with the same name. `advisor` is built in, and no file may define `waffle`.

A fresh agent's prompt is its body, plus the skills it names, the environment, repository instructions and `prompt.Subagent`. A fork gets the main prompt with `prompt.Fork` appended.

## Prompts

`internal/prompt` holds every prompt but the judge's, so the voice stays the same everywhere:

- `waffle.go`: the main agent's character and the sections for agents, the scratchpad and memory.
- `agents.go`: subagents, forks and the advisor.
- `tasks.go`: the helper calls: session title, recap, reflection, compaction and answering from a web page.
- `setup.go`: the `/waffle` brief.
