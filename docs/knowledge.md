# Knowledge and agents

Three packages decide what an agent is told. `internal/knowledge` finds instructions, skills and commands, and assembles the main prompt. `internal/agent` defines the agents. `internal/prompt` holds the words.

## The repository

`knowledge.DetectRepo` asks git for the root, the branch and the `origin` remote. The repo's name is its folder, or the main checkout's folder when this is a worktree, so memory and trust are shared across worktrees. Outside git, the current folder names the repo for memory and trust, but none of its files are read: `Repo.Checkout` is empty, so instructions, skills, agents, commands and guard rules come from `~/.waffle` alone.

## Where knowledge lives

Waffle reads the files other harnesses share, from its own folder and from the repository:

| What | Global, in `~/.waffle` | Repository |
|---|---|---|
| Instructions | `WAFFLE.md`, else `AGENTS.md` | `WAFFLE.md`, else `AGENTS.md`, else `CLAUDE.md`, at the root |
| Skills | `skills/<name>/SKILL.md` | `.waffle/skills/<name>/SKILL.md`, which win over global ones |
| Agents | `agents/<name>.md` | `.waffle/agents/<name>.md`, which replace global ones |
| Commands | `commands/<name>.md` | `.waffle/commands/<name>.md`, which replace global ones |

A repository's `.waffle/` (`config.RepoDir`) mirrors `~/.waffle`. Only one instructions file is read in each place, so `WAFFLE.md` is Waffle's complete guide to a repository, and `AGENTS.md` or `CLAUDE.md` serve when there is none. A git repository at the home folder is never read as a repository, since its `.waffle/` is Waffle's own.

`/waffle` (`Knowledge.SetUp`) creates `.waffle/` with a commented `config.toml` and empty `skills/`, `agents/` and `commands/`, then asks the agent (`prompt.Setup`) to read the instructions already there, map the code, learn the conventions from git log, run the quick and safe commands, and write or rework `WAFFLE.md` as a complete guide: overview, layout, commands, architecture, conventions, environment and pitfalls.

## Skills

A skill is a folder with a `SKILL.md` whose frontmatter has `name` and `description`, one level down in a `skills/` folder, and it may be a symlink. Every skill is listed in the prompt with its description. When two share a name, the repository's wins and the other is reported as a warning. The agent reads a skill's body with `skill_load`, and `skill_list` searches them all.

## Commands

Each command file becomes `/name`. `Expand` swaps the line for the file's body, with `$ARGUMENTS` replaced by the rest of the line, or the rest appended. Built-in commands (`client.Commands`) always win.

## The main prompt

`Knowledge.MainPrompt` builds it once per session, in this order: Waffle's character (`prompt.Waffle`), the environment (folder, repo, git, platform, date, scratchpad), the other live sessions ([sessions and worktrees](worktrees.md)), global instructions, the skills, the agents, repository instructions, memory, and the output of `SessionStart` hooks. `waffle -print-prompt` prints it.

## Agents

`agent.Load` reads the agent files from both places. Frontmatter: `name`, `description` (required), `model` (a tier, slug, or `inherit`; `opus`, `sonnet` and `haiku` map to maple, caramel and butter), `effort`, `tools`, `disallowedTools`, `skills` and `context` (`fresh` or `fork`). Claude Code tool names (including `Task` and `TodoWrite`) map to Waffle's (`tool.FromStandard`). A repo agent replaces a global one with the same name. `advisor` and `researcher` are built in, and no file may define `waffle`.

A fresh agent's system prompt is its body, plus the skills it names, repository instructions and `prompt.Subagent`; its working directory, date and scratchpad (`agent.Context`) lead its task. A fork gets the main prompt and `prompt.Fork` leads its task (`agent.ForkTask`). Keeping what changes out of the system prompt keeps it cacheable: see [the prompt cache](turn.md#the-prompt-cache).

## Prompts

`internal/prompt` holds every prompt but the judge's, so the voice stays the same everywhere:

- `waffle.go`: the main agent's character and the sections for agents, the scratchpad, sessions and memory. `Knowledge.MainPrompt` builds the system prompt from what every session in a checkout shares; `knowledge.SessionContext` builds the note at the top of the first message from what is particular to one session.
- `agents.go`: subagents, forks, the advisor and the researcher.
- `tasks.go`: the helper calls: session title, recap, reflection, compaction and answering from a web page.
- `setup.go`: the `/waffle` brief.
