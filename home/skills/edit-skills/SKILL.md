---
name: edit-skills
description: Change the setup - add, edit, rename or retire a skill, an agent or the instructions, turn a correction into a rule. Use for any change in ~/.waffle or a repository's .waffle/, or when a skill misbehaved.
---

# Skills

Every line is paid for in each session that loads it. The best edit is often a deletion.

1. **Evidence:** change a rule only after a correction from the user or a repeated mistake.
2. **One owner:** find the file that should have prevented it (`grep -rn` in `~/.waffle`) and write the rule only there; others link to it. Delete what it replaces.
3. **Write** short, checkable instructions. Leave out what a good model already does.
4. **Check:** every `SKILL.md` and agent file opens with frontmatter holding `name` and `description`; relative links point at files that exist. A new session picks the change up.

| What | Where |
|---|---|
| When a skill loads | Its description (200 characters at most) and the [context table](../how-we-work/SKILL.md#skills-by-context) |
| What every load needs | `skills/<name>/SKILL.md`, 120 lines at most |
| What some loads need | `references/` beside it, linked at the step that needs it |
| Our choices in a technology | One page in `stack/references/` |
| An agent | `agents/<name>.md`: `name`, `description`, `model` (butter, caramel or maple), `effort`, `tools` or `disallowedTools`, `skills`, `context` |
| Names | One plain word |
| Rules for every session, and facts about the user | `~/.waffle/WAFFLE.md` |
| Facts about a repository | That repository's `WAFFLE.md` or `AGENTS.md` |
| Skills and agents for one repository | Its `.waffle/skills/` and `.waffle/agents/` |
