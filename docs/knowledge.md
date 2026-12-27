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

A repository's `.waffle/` (`config.RepoDir`) mirrors `~/.waffle`. Every instruction, skill, command and agent file is read through `config.ReadOwn`: one inside the repository that resolves outside it, through a symlink, is skipped, and nothing that is or links to Waffle's settings, hooks, MCP list, credentials or trust is ever read. Global files may link anywhere, such as a skills repository. Only one instructions file is read in each place, so `WAFFLE.md` is Waffle's complete guide to a repository, and `AGENTS.md` or `CLAUDE.md` serve when there is none. A git repository at the home folder is never read as a repository, since its `.waffle/` is Waffle's own.

`/init` (`Knowledge.SetUp`) creates `.waffle/` with a commented `settings.toml` and empty `skills/`, `agents/` and `commands/`, then asks the agent (`prompt.Setup`) to read the instructions already there, map the code, learn the conventions from git log, run the quick and safe commands, and write or rework the repository's instructions file as a complete guide: overview, layout, commands, architecture, conventions, environment and pitfalls. The file is the one Waffle reads there, `WAFFLE.md`, `AGENTS.md` or `CLAUDE.md`, or a new `AGENTS.md` when there is none.

## A clean slate

Waffle ships no skills, agents, commands or instructions. [home/](../home) holds only `settings.toml`, embedded in the binary (`waffle.Home`), which `config.InstallHome` writes when `~/.waffle/settings.toml` does not exist (and `waffle -setup defaults` on request), never overwriting. What Waffle is stays in the binary: its character (`prompt.Waffle`), the subagent and fork wrappers, and the helper prompts. `~/.waffle/SYSTEM.md` replaces the character for a user who wants another one; everything after it in the prompt stays.

Nothing about skills or agents reaches the prompt or the tool set until a file defines one: the `<skills>` section and the `skill_list` and `skill_load` tools appear with the first skill, the `<agents>` section and the `agent` tool with the first agent.

## Skills

A skill is a folder with a `SKILL.md` whose frontmatter has `name` and `description`, one level down in a `skills/` folder, and it may be a symlink. Every skill is listed in the prompt with its description. When two share a name, the repository's wins and the other is reported as a warning. The agent reads a skill's body with `skill_load`, and `skill_list` searches them all.

## Commands

Each command file becomes `/name`. `Expand` swaps the line for the file's body, with `$ARGUMENTS` replaced by the rest of the line, or the rest appended. Built-in commands (`client.Commands`) always win.

## The main prompt

`Knowledge.MainPrompt` builds it once per session, in this order: Waffle's character (`prompt.Waffle`, or `SYSTEM.md`), the environment (folder, repo, git, platform, date, scratchpad), the other live sessions ([sessions and worktrees](worktrees.md)), global instructions, the skills, the agents, repository instructions, memory, and the output of `SessionStart` hooks. `waffle -print-prompt` prints it.

## Agents

`agent.Load` reads the agent files from both places. Frontmatter: `name`, `description` (required), `model` (an alias, a slug, or `inherit`; Claude Code's `opus`, `sonnet` and `haiku` map to an alias of that name, else `strong` or `main`, `main`, and `fast`; with none the agent runs on the current model), `effort`, `tools`, `disallowedTools`, `skills` and `context` (`fresh` or `fork`). Claude Code tool names (including `Task` and `TodoWrite`) map to Waffle's (`tool.FromStandard`). A repo agent replaces a global one with the same name. No agent is built in: an agent exists when its file does, and no file may define `waffle`, the main agent.

A fresh agent's system prompt is its body, plus the skills it names, repository instructions and `prompt.Subagent`; its working directory, date and scratchpad (`agent.Context`) lead its task. A fork gets the main prompt and `prompt.Fork` leads its task (`agent.ForkTask`). Keeping what changes out of the system prompt keeps it cacheable: see [the prompt cache](turn.md#the-prompt-cache).

## Prompts

`internal/prompt` holds every prompt but the judge's, so the voice stays the same everywhere:

- `waffle.go`: the main agent's character and the sections for agents, the scratchpad, sessions and memory. `Knowledge.MainPrompt` builds the system prompt from what every session in a checkout shares; `knowledge.SessionContext` builds the note at the top of the first message from what is particular to one session.
- `agents.go`: subagents and forks.
- `tasks.go`: the helper calls: session title, recap, reflection, compaction and answering from a web page.
- `setup.go`: the `/init` brief.
