# Knowledge

What waffle knows about me and the work: instructions, always read, and skills, listed or found on demand.

Skills are standard `SKILL.md` folders: frontmatter `name` and `description`, then the body. The folders are for me; the model sees one flat list.

## Layout

```
<skills root>/
  WAFFLE.md             global instructions (today's how-we-work)
  core/<skill>/         always listed
  projects/<repo>/      listed when working in <repo>
  agents/<name>.md      agent definitions
  <category>/...        any other folder (creative/, writing/...): on demand
<repo>/
  WAFFLE.md             repo instructions, else AGENTS.md
  .waffle/skills/       shared skills; listed
  .waffle/agents/       shared agent definitions
```

The rule: `WAFFLE.md` is always read, `core` and the current project are listed, everything else is found on demand. Only `core`, `projects` and `agents` are special names.

## Main agent's prompt

In this order, built once per session and never changed:

1. Global `WAFFLE.md`.
2. The name and description of every listed skill.
3. A line saying more skills exist and `skill_list` finds them.
4. The repo's `WAFFLE.md`, else `AGENTS.md`.

A loaded skill arrives as a tool result, so the prompt stays byte-identical and cached.

## Rules

- **Repo:** the folder name of the main git checkout (`git rev-parse --git-common-dir`), so worktrees count as their repo; outside git, the current directory's name.
- **Same name twice:** the most specific wins: project, then `.waffle`, then core, then categories. waffle warns at startup.
- Category folders nest at any depth; all of them flatten into the list.

## Config

`skills`: the skills root.
