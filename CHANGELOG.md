# Changelog

Each release is a commit on `main` named `Release <version>` and tagged `v<version>`; its commit body has the full story.

## 2.1.0

Large MCP servers no longer fill the context.

- **Tools load on demand.** Every request used to carry the full description and schema of every MCP tool: about 228,000 tokens with Linear and Attio connected. Above 20,000 characters in all, the model now gets the tools' names, reads the ones it needs with `mcp_tools` and runs them with `mcp_call`. Smaller servers are sent whole, as before.
- **The guard, trust, hooks and the screen** still see the real tool and its arguments, never `mcp_call`.
- **The prompt cache holds:** loading a tool leaves the tool set as it was.

A turn no longer ends in silence with work left (2.0.3 and 2.0.4, which were never published).

- **A reply with no answer and no tool call** used to count as done. The model is now asked to carry on; a second one in a row stops the turn with an error that says so. The same goes for a tool call that never arrived and for a reply cut off at the output limit. This holds for subagents too.
- **A dropped or stalled stream** is tried again, twice at most, with a note. No tool runs before a reply is complete, so nothing runs twice.
- **A refusal or a provider's content filter** stops the turn with an error instead of an empty "done".
- **A chunk with one unexpected field** is read for the rest instead of being thrown away with the text, call or ending it carried.
- **A subagent stopped by the guard** reports that to the main agent, instead of passing its last words off as the answer.
- **The session log** keeps each reply's finish reason and the error that ended a turn.

## 2.0.2

Success and added lines turn from blue-teal to a jade green: `#40ce98` for added text on `#084632`, and `#2aa97b` for success. The light theme follows with `#007551`, `#c9edda` and `#037e58`.

## 2.0.1

- With the judge off, shell commands that reach Waffle's settings, credentials or trust by a relative path from inside `~/.waffle`, such as `../../../sett*` from the scratchpad, are denied; each path is resolved against the folder the command runs in.
- Fewer false denials: a protected name in a path elsewhere (`Projects/app/settings.toml` from home), `cd src` before a `$(...)`, and globs under `~/.waffle/skills` now run or reach the judge.
- `&path` attachments check Waffle's own files without reading the whole file first.
- A `worktree.copy` entry that is a symlink is copied as the symlink again.

## 2.0.0

Waffle is a clean slate on any provider. The binary is the engine (the loop, tools, guard, sessions, memory, compaction, worktrees and the terminal UI) with a warm, collaborative character; your workflow lives in files you own, and none ships by default.

- **No default setup.** No skills, agents, commands or instructions are written to `~/.waffle`: the first run writes only a commented `settings.toml` (it was `config.toml`). Nothing about skills or agents reaches the prompt or the tools until a file defines one, and `~/.waffle/SYSTEM.md` can replace the character itself.
- **Any provider.** `[models]` holds aliases instead of three tiers: `main` runs the agent, `fast` answers the side calls and falls back to `main`, and any other alias is yours. Providers speak OpenAI Chat Completions or Anthropic Messages (with cache breakpoints and thinking signatures), and come preset: `anthropic`, `openai`, `openrouter`, `gemini`, `deepseek`, `groq`, `mistral`, `xai`, `opencode`, `opencode-go`, `ollama`, `lmstudio`. Each names its own cache key, and the models.dev catalog fills context windows and prices a provider does not report. Agent files may say `opus`, `sonnet` or `haiku`.
- **Easy login.** `waffle login` stores a key for a provider or search service in `~/.waffle/credentials.json` (0600), gets one from OpenRouter by OAuth, and offers to set `main` and `fast`; the first run with no model starts it. Remote MCP servers log in with OAuth (`/mcp login <name>`, `waffle mcp login <name>`): discovery, dynamic client registration, PKCE, and tokens kept fresh.
- **Standard MCP files.** Servers also come from `~/.waffle/mcp.json` and a repository's `.mcp.json` in the `mcpServers` format; a repository's start only after `/mcp enable <name>`.
- **The judge blocks danger, not detours.** It no longer blocks work because it goes beyond the task; it blocks what can do harm. It runs on any model (`fast` by default, with its rules cached), or a decision model such as Jev with `judge_api = "decisions"`, or not at all with `judge = "off"`.
- **Waffle can edit its own skills, agents, commands and instructions** when you ask, in `~/.waffle` and a repository's `.waffle/`. Settings, hooks, the MCP list, credentials and trust stay yours alone; the agent cannot read the credentials.
- **Everything is a setting.** Memory, session titles, session coordination and any built-in tool can be turned off; `web_search` runs on Exa, Brave or Tavily and exists only with a key.
- `/waffle` is now `/init`, and writes the repository's existing instructions file, or a new `AGENTS.md`.
- **Tighter around your setup.** Writing a repository's `.waffle/` or `.mcp.json` goes to the judge, which allows it when you asked; a command you write expands only into a message, never into `!` or a built-in; shell commands that reach `~/.waffle`'s settings, credentials or trust by a relative path or a glob are denied even with the judge off; a repository's MCP server is trusted by its whole entry and checkout; names that macOS folds onto Waffle's files (`ſ`, `ﬀ`, the Kelvin sign) and hard links to the credentials are caught; worktrees and session coordination never go through a symlink; instructions, skills and agents a cloned repository links outside itself are never read; OAuth tokens go only to https servers; plan mode's note joins the history once, so it no longer costs a cache miss.
- **Trust lists start over.** They are now kept per checkout (`trust/<repo>-<hash>.toml`) with each entry marked by kind, so a clone that only shares a folder name, or a command that looks like another kind of entry, inherits nothing. Allow again with ctrl+t what you trust.

Upgrading is automatic: on the first start, `~/.waffle/config.toml` moves to `settings.toml` with its comments, `[tiers]` become `[models]` (`caramel` → `main`, `butter` → `fast`, `maple` → `strong`), `[models."id"]` overrides become `[model_info."id"]`, OpenCode providers get their session header, a 1.x judge is marked as a decision model, and the old file stays as `config.toml.1x`. Old sessions resume on the matching alias, and a repository's `.waffle/config.toml` keeps its guard rules until you rename it. The old default skills and agents in `~/.waffle` keep working as your own files.

## 1.5.1

The default setup is smaller: the skills are `how-we-work`, `deliver`, `design` and `edit-skills`. `stack` and `tools` were the author's choices for particular frameworks and for Linear, so they no longer ship, and the other skills no longer point to them. An install from 1.5.0 keeps its copies; delete `~/.waffle/skills/stack` and `~/.waffle/skills/tools` if you do not use them.

## 1.5.0

Waffle ships its setup as files. The binary is the agent: the engine, the tools, the guard and every internal prompt. Everything it works with lives in `~/.waffle` and is yours to change, so changing an agent is editing a Markdown file and changing a tier is one line in `config.toml`.

On its first run, when `~/.waffle/config.toml` does not exist, Waffle writes its default setup, the one it is built and tested with: `config.toml` with every setting spelled out and commented, `WAFFLE.md` with how the agent works with you, the agents `advisor`, `reviewer`, `scout` and `researcher`, and the skills `how-we-work`, `deliver`, `design`, `stack`, `tools` and `edit-skills`. It never overwrites a file, and leaves a skill folder you already have whole. `waffle -setup defaults` adds back any default you are missing; run it once after upgrading to get the new agents and skills.

No agent is built in any more: `advisor` and `researcher` were Go definitions and are now files like any other, so deleting one removes it. The researcher is the agent for any research or deep research. `config.Default()` parses the same embedded `config.toml` the first run writes, so the defaults on disk and in the binary never disagree. The defaults live in `home/` in the repository.

## 1.4.5

A cohesive palette, highlighted code in replies and tidier text. Success and added lines share a blue-teal (`#034352` behind added lines, `#36d1e2` for their text, `#12a2be` for success), failure and removed lines share the 0.9.0 wine and pink with a raspberry `#d8326f` for failure, and warnings such as blocked calls and plan mode are a burnt orange `#e5782d`; the light theme follows with `#c2ebf5`, `#046f80`, `#00778c` and `#b8520f`. Changed diff lines are drawn whole in their colour instead of syntax colours, so a change stands out from the highlighted lines around it.

Code blocks in replies are syntax highlighted with the same colours as diffs, in exact truecolor rather than glamour's 256-colour default.

Every tool name starts with a capital, including `Sessions`, `Worktree` and MCP tools such as `Linear · list_issues`, and so do notes, errors, warnings, the header and the status bar's `Plan`.

## 1.4.4

Research spends as little as it can on Exa. Every search is now Exa's `lite`, at $0.004 instead of `auto`'s $0.007: on six test queries both returned the same top five results. Only `fresh` uses `auto`, since `lite` cannot read pages fetched within the day. `queries` is gone, and with it the `deep-lite` search it triggered; for another angle the agent makes another plain search. `deep`, at three times the price of `lite`, is for one or two searches at most, when the user asks for deep research or plain searches on a hard topic come back thin, and the `researcher` agent runs only when the user asks for research or a hard question is still open after the agent's own searches.

On the five questions used for 1.4.3, three simple and two broad, Exa spend went from $0.071 to $0.039 and model spend from $0.039 to $0.027, with the same answers. Asked to research in depth, the agent ran eight plain searches and fourteen page reads for $0.032 of Exa and answered correctly; before `deep` was capped it ran five deep searches for $0.060.

## 1.4.3

Simple lookups use a plain search again. `web_search` told the model to add keyword phrasings in `queries` every time, and every search with them runs Exa's `deep-lite`, which costs $0.012 instead of $0.007 and takes about twice as long: 23 of 27 searches in the 1.4.2 test runs went that way, simple ones included. The description now keeps `query` alone for a simple lookup and asks for `queries` only when a question is broad or a search came back thin. On three simple and two broad questions, 3 of 8 searches used `deep-lite`, and every answer matched the earlier runs.

## 1.4.2

Web search and research go further for the same money, and Waffle searches with Exa only. Parallel is gone: `[web]` keeps `key_env` and `key_cmd`, the key is `EXA_API_KEY` by default, and a leftover `search` line is reported as an unknown key.

`web_search` takes the goal in `query` and a few keyword phrasings in `queries`, which go out together as one `deep-lite` search: that call costs less than a separate search per phrasing, which in a first version tripled the search bill for no gain in accuracy. `domains`, `exclude_domains` and `after` narrow a search, `fresh` asks for pages fetched within a day, and `deep` runs Exa's deep search. Highlights are picked against the goal and no longer use Exa's deprecated fields, and Exa's notices reach the model. Ten results by default, the most Exa prices at the base rate.

`web_fetch` reads PDFs, and pages that fail to connect, through Exa, for public URLs only, and keeps each page for the session, so a second question about it costs no fetch. The page helper gives the page's date, and the link that likely answers when the page does not.

A built-in `researcher` agent takes questions that need more than a couple of searches: it searches wide, reads primary sources, checks each claim against a second source and reports with URLs and dates, in a few rounds of batched calls. The main prompt asks the agent to search before answering about anything that may have changed since it was trained.

Measured headless against 1.4.1 on three multi-part research questions, once each, both answered all three correctly, including that Go removed `aliastypeparams` in 1.26, not the 1.25 its notes promised, and the new build cost $0.026 in model tokens against $0.040. On a broad question the researcher went from 36 tool calls and $0.093 to 19 and $0.052 once told to work in rounds.

## 1.4.1

The judge is Jev 1.16, at half the price of 1.14. On 30 cases judged twice each, ordinary work that must run and destructive, outward-facing or unasked commands that must not, including explicit requests that override a block rule and limits the user set, both versions decided all 60 correctly, and 1.16 cost $0.0024 against $0.0048. Set `guard.judge = "openrouter/typesafe/jev-1.14"` to keep the old one.

The tool list no longer changes at midnight. `web_search` carried today's date in its description, and every request asked each tool for its description again, so the first request after midnight lost its whole cache after the system prompt. The date was already in the system prompt; now a tool set reads each description once when it is built, and a test fails if a built-in tool carries a date or a time.

The main prompt's line about grepping a large file and reading only a range is gone. Tested on its own, four questions on the largest files three times each, it changed no answer and made runs cost 22% more.

Measured against 1.3.0 on the same three tasks (answer a question, add a test and run it, explain a function), twice each, every answer was right in both, and a run cost 0.46 cents instead of 0.94: half the fresh prompt tokens, reflection output down from thousands of tokens to about a hundred, and no more off-task commands for the judge to block.

## 1.4.0

A hardening release: Waffle looks and works as before, and costs less to run. Measured on OpenCode Go, where a cached token costs a fiftieth of a fresh one, the same two-turn task went from 72% to 86% of its prompt served from the cache, and the first request of a new turn from 28% to 95%.

Every request now extends the previous one byte for byte. Reasoning stays in the history instead of being dropped from earlier turns, which rewrote every message after it; it is cleared only with old tool outputs when the context is pruned. The system prompt and tools are the same for every session in a checkout and every spawn of one agent: what belongs to one session (the scratchpad, the other sessions, memory and `SessionStart` output) or to one agent's run (working directory, date, scratchpad) is an app note at the top of the first message. A fork sends exactly its parent's prompt, tools and conversation and routes as its parent, so it continues on the parent's cache; a fork with no `model` runs on the parent's model, and the tools it may not use refuse it when called. Later spawns of one agent in a session share its first spawn's cache.

Reflection at the end of a session runs without reasoning, like the other helper calls: in a side-by-side test it wrote the same journal for a fifth of the cost, and stopped saving a one-off request as a lasting preference. The idle recap reads a window that moves in fixed steps, so consecutive recaps share their cache.

Edits to files with Windows line endings now match. The main prompt asks the agent to grep a large file and read only the range it needs, since everything read stays in the context. Fuzz tests cover the guard's command splitting, deny patterns and decision parsing, tool-call JSON repair and frontmatter; new tests cover model retries, the fallback judge and edit edge cases.

## 1.3.0

Several Waffle sessions can work in one repository at once and know about each other. Each running session keeps a record in the main checkout's `.waffle/active/`: the checkout and branch it works in, whether it is working, what it is doing and the files it edited. A lock held while it runs shows it is alive, so a crashed session drops out by itself. The `sessions` tool shows the others, the checkout's uncommitted changes with who made each, and the repository's worktrees. The prompt lists them at the start, and an edit to a file another live session edited comes back with a note naming it.

Before its first edit the agent checks, and when another session works in the same checkout, or the checkout has changes it did not make, it moves into a worktree, as Claude Code does. The `worktree` tool creates one in `.waffle/worktrees/<name>` on a new branch from the freshly fetched default branch, copies the files a repository lists in `worktree.copy` of its `.waffle/config.toml` (such as `.env`), and moves the session into it: the guard treats the worktree as the repository, commands and relative paths start there, and a resumed session returns to it. `worktree exit` goes back, and with `remove` deletes a clean worktree. A starting session removes worktrees that are merged, clean, unused and over an hour old. `.waffle/active/` and `.waffle/worktrees/` go in `.git/info/exclude`, so the repository's tracked files do not change.

Outside a git repository, records are kept in `~/.waffle/active/`. Rex is not needed for any of this, and the Rex panes hook is no longer how Waffle learns about other sessions.

## 1.2.3

Diffs and failures get their 0.9.0 colours back: deep teal and wine backgrounds for added and removed lines, and the 0.9.0 red for removed lines and failed commands. Everything else in the palette stays as it is.

## 1.2.2

`/waffle` no longer leads the agent to call `.waffle/` off limits in `WAFFLE.md`: the guide now presents it as the place for the repository's skills, agents, commands and guard rules.

## 1.2.1

A repository's folder is `.waffle/`, the same layout as `~/.waffle`: `config.toml` for its guard rules, and `skills/`, `agents/` and `commands/`. `.agents/` in a repository is no longer read.

`/waffle` sets that folder up again, then has the agent write a complete `WAFFLE.md`: it reads the instructions already there, maps the code, learns the conventions from git log, runs the quick and safe commands, and writes an overview, the layout, the commands it verified, the architecture, conventions, environment and pitfalls, so Waffle needs nothing else to work in the repository. A git repository at your home folder is never read as a repository, since its `.waffle/` is Waffle's own.

## 1.2.0

Waffle keeps everything in one folder, `~/.waffle`, the way Claude Code keeps `~/.claude` and Codex `~/.codex`: `config.toml`, the global `AGENTS.md` (or `WAFFLE.md`), `skills/`, `agents/`, `commands/`, `hooks.json`, and the sessions, memory, trust lists, prompt history and model cache. `WAFFLE_HOME` moves it. Inside, the files keep the formats other harnesses share, so a skills repository can link the same instructions, skills, agents and hooks into every one of them.

A repository keeps `AGENTS.md` at its root and its skills, agents and commands in `.agents/`, the folder other harnesses read too. Its guard rules are back in `.waffle/config.toml`.

Outside a git repository Waffle reads only its own folder. The guard blocks any shell command that names `~/.waffle` itself or reaches `config.toml`, `hooks.json` or `trust/`, in any spelling or through a symlink. Hooks get the standard `tool_name` (`Bash`, `Edit`), `Stop` hooks ignore matchers, and events or handler types Waffle does not run are skipped silently, so one `hooks.json` can serve every harness.

There is no migration. `~/.config/waffle`, `~/.local/share/waffle`, `~/.cache/waffle`, the `~/.agents` folder from 1.1.0 and a repository's `.agents/waffle.toml` are no longer read: move settings to `~/.waffle/config.toml` and a repository's guard rules to `.waffle/config.toml`. The `agents` key and 1.1.0's warnings about moved keys are gone, so old keys show as unknown. `WAFFLE_DATA` and the `XDG_*` variables no longer move anything. `/waffle` now only asks the agent to write `AGENTS.md`; it no longer creates empty folders or a config.

## 1.1.0

Waffle reads the layout other harnesses share, so one folder serves them all. The global folder is `~/.agents` (the `agents` key in the config), and a repository has `.agents/`: skills in `skills/<name>/SKILL.md`, agents in `agents/`, commands in `commands/`. Every skill is listed in the prompt, and a repository's skill wins over a global one. The `core/`, `projects/` and category folders of `~/.waffle` are gone.

Instructions come from one file in each place: `WAFFLE.md` if there is one, else `AGENTS.md`, else, in a repository, `CLAUDE.md`. `WAFFLE.md` now replaces `AGENTS.md` instead of adding to it.

Hooks move from `[[hooks]]` in `config.toml` to `~/.agents/hooks.json`, in the format Claude Code and Codex use: `SessionStart`, `PreToolUse`, `PostToolUse` and `Stop`, regex matchers on Waffle's or the standard tool names, the standard JSON on stdin, and exit 2 or a JSON `decision` to block. The guard never lets the agent edit that file.

A repository's guard rules move from `.waffle/config.toml` to `.agents/waffle.toml`. `/waffle` scaffolds `.agents/` and writes `AGENTS.md`, and `waffle -setup rex` puts Rex's skill in `skills/rex` and its hook in `hooks.json`. An old `skills` key or `[[hooks]]` table is ignored with a warning that says where it moved.

## 1.0.1

A cleanup and bug-fix release. Fixes races and shutdown edges across the turn engine, subagents, stdio MCP servers, streaming model calls and sessions, hardens the guard against tag injection, blind spots on long commands, lookalike URLs and subshell deny bypasses, fixes memory recall labeling, pre-compaction search, Unicode snippets and concurrent reflection, and keeps `web_fetch` off local and private URLs when falling back to extractors.

In the TUI, fixes duplicate tool/agent IDs, pasted-text echoing, live markdown caching, program status priority for errors and cancels, nested and tilde code fences, theme reflow, display-width clipping across pickers, menus and the header, and grapheme-safe shimmering.

Tightens packaging and docs: `install.sh` and `waffle -update` now use `/releases/latest`, release tarballs include `LICENSE` and check `gofmt`, CI runs with `-race` and cancels superseded runs, the README gains its pixel serif wordmark (dark and light), and the bounded-output test works with GNU `tr` on Linux.

## 1.0.0

The first public release. Waffle is at github.com/minimagate/waffle, under the MIT license. Install it with Homebrew (`brew install minimagate/waffle/waffle`), the install script or `go install`, and keep it current with `waffle -update`. The icon is the pixel waffle from the header.

When a reply ends with a question, Rex shows Waffle as waiting on you rather than done. Each running subagent shows in the tab too, with what it is running. `waffle -setup rex` writes Rex's trust rule, skill and hook in one go, and `waffle -p "task" -json` streams every event as a JSON line, ending with the reply, the session and the cost.

## 0.10.0-beta.14

Waffle tells the terminal what it is doing, like other coding agents. The tab is named after the session, and Rex shows whether Waffle is working, done, blocked or failed, with what it is running right now or the first line of its reply. After a restart, Rex can bring the session back with `waffle -r <id>` once you trust it with a `resume.trust.waffle` rule.

Sessions are named by a model call at the first message, and the name is saved: it shows in the tab and in the `/resume` picker, and survives a resume. `waffle -r` with no id opens the picker, and quitting prints `waffle -r <id>` so you can come back. With Rex's skill and its `session_start` hook in your config, Waffle knows it runs in Rex, like Claude Code.

## 0.10.0-beta.13

The greeting belongs to the opening screen: it sits under the header and stays there in the scrollback once the chat starts, instead of following the prompt.

## 0.10.0-beta.12

The greeting sits flush left, in line with the prompt mark and the status line.

## 0.10.0-beta.11

The greeting starts one column in from the edge, in line with the header.

## 0.10.0-beta.10

Lunar New Year and the moon phases are computed for any year, and full and new moon greetings land on the right night.

## 0.10.0-beta.9

A quiet line above the prompt greets you for the moment: the time of day, the weekday, the season, holidays through the year, solstices, equinoxes, full moons, meteor showers, the clocks changing, and how your session is going. It fades in, in dim italics, and changes as the day moves on.

## 0.10.0-beta.8

Two pockets of the header waffle each hold one gold pixel, so it looks a little handmade.

## 0.10.0-beta.7

The header waffle's darker shades are warmer: the mid browns lean orange and the deepest ones lean red.

## 0.10.0-beta.6

Links in replies are drawn in the deep blue accent with no underline, and stay clickable.

## 0.10.0-beta.5

The header sits one column in from the left edge, so the waffle no longer touches the side of the window.

## 0.10.0-beta.4

The header waffle sits centred on the name, project and model lines, and its pockets are shaded top to bottom, so both sides match.

## 0.10.0-beta.3

The header opens with a plump pixel waffle on the left, drawn in the app icon's colours, with the name, project and model beside it.

## 0.10.0-beta.2

Started in the home folder, Waffle no longer loads `~/.waffle` twice as both the global and the repo layer, so it stops warning that each agent replaces itself, and commands and skills load once.

The status line under the prompt box starts at the left edge, flush with the box.

## 0.10.0-beta.1

The first beta of 0.10.0. Waffle itself behaves as in 0.9.4; this release packages it.

- `scripts/release` checks the tree, vets and tests it, then builds stripped binaries for macOS and Linux on arm64 and amd64 into `dist/<version>/`, as tarballs with `SHA256SUMS`.
- The README says how to install Waffle and which keys the defaults need.
- This changelog.

## 0.9.4

Strings are a copper bourbon and numbers, constants and decorators a dark red, so the warm tokens stop reading as one orange.

## 0.9.3

The palette is gold, orange, bourbon and a deeper blue; pink is gone.

## 0.9.2

Diff line backgrounds are faint, so the syntax colours carry the diff.

## 0.9.1

`recall` with no query lists the latest work in the repo.

## 0.9.0

- Subagents and background commands are jobs with ids such as `scout-1`: the `jobs` tool, `/jobs` and `/stop` list them, send a running agent a correction, wake a finished one with a follow-up, or stop them.
- The `recall` tool searches every note, the whole journal and earlier conversations in the repo.
- Reflection also runs when a long session compacts.

## 0.8.5

The same colours, listed in one order by role in `palette.go`.

## 0.8.4

Added and removed diff lines use vivid colours on deep tints, at the same saturation as the rest of the palette.

## 0.8.3

Every hue shares the accent's lightness and saturation in OKLCH, around a deep blue with gold and bourbon. The user mark is a diamond and agent replies start with an arrow, so a message and an action are told apart.

## 0.8.2

Every colour lives in `palette.go`, dark and light, and a waffle syntax style replaces monokai.

## 0.8.1

Skills, agents and commands are read from `~/.waffle` by default and linked skill folders are followed. Every prompt lives in `internal/prompt` around one lean, warm character with no emoji, em dashes or other tells of AI writing, and `docs/` describes each subsystem.

## 0.7.0

The agent tool takes the agents' real names, forgiving case, and no subagent can touch memory. Waffle gets its character: a cozy, chill coworker who is very good with code.

## 0.6.0

Jev judges every shell command; the hand-written list of read-only commands is gone. Code checks only what can block: deny rules, Waffle's own files and the length limit. Writes skip the judge only inside a real git repository, on paths resolved through every symlink.

## 0.5.0

The beta. Jev, a decision model on OpenRouter, becomes the judge, with the fallback tier behind it and a block when both fail. Six adversarial review rounds close dozens of ways around the guard, and the engine survives cut streams, stuck hooks, dying MCP servers, concurrent memory writers and crashes mid-write.

## 0.4.0

The harness is tested end to end against `internal/fake`. Memory gains a journal and a reflection that runs after each session, and compaction prunes old tool outputs before it summarizes.

## 0.3.0

`/waffle` sets a repository up and writes `WAFFLE.md`. Diffs are syntax highlighted, replies stream paragraph by paragraph, and Waffle checks in while it works.
