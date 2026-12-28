# Tools

`internal/tool` holds the built-in tools and the environment they run in.

## The contract

A `Tool` has a name, a description, a JSON schema, an **effect** and `Run(ctx, env, args) Result`. The effect is all the loop and the guard need to know:

| Effect | Means | Tools |
|---|---|---|
| `read` | Changes nothing; runs in parallel | read, glob, grep, skill_list, skill_load, web_search, web_fetch, todo, recall, sessions |
| `write` | Changes a file | write, edit, worktree |
| `exec` | Can do anything | bash, memory, most MCP tools |
| `agent` | Starts or manages a subagent; runs in parallel | agent, jobs |

A `Result` is the text for the model, an error flag, a diff for the screen and, for images, an image block. Long output is clipped to 30,000 bytes, keeping the head and the tail.

## The environment

One `Env` per session holds what tools share:

- The **working directory**, which carries over between `bash` calls: each call ends by writing its `pwd` to a temp file.
- **Freshness**: a file must be read before it is overwritten or edited, and must not have changed on disk since. This stops edits to text the model never saw.
- `Snapshot`, called before every write so `/rewind` can undo it.
- `Jobs`, the registry of agents and background commands, shared by the main agent and its subagents. Each job has an id, a state (running, done, failed, stopped), a label and its log or last answer; `Owner` scopes a subagent to its own jobs.
- The pieces other parts provide: `Skills`, `Memory`, `Search` (web search), `Ask` (a helper model answering from a page), `Agent` (spawning), `OnBgDone` (background jobs finishing), `Live` (this session's live record) and `Worktrees` (the main checkout and what a new worktree copies).

## The tools

A session's tool set is fixed when it starts, so the prompt cache holds, and holds only the tools that have something to do: `skill_list` and `skill_load` with at least one skill, `agent` with at least one agent, `web_search` with a search key, `memory` and `recall` with memory on, `sessions` and `worktree` in a git repository with `sessions.coordinate` on. `tools.disabled` leaves out any other. MCP tools join with the first message, and again after `/mcp login` or `/mcp enable`; large servers are sent by name and loaded on demand ([MCP](mcp.md#tools)).

- `read` numbers lines, pages large files with offset and limit, lists folders, and returns images as images.
- `write` and `edit` return a diff. `edit` needs `old_string` to match once, unless `replace_all`.
- `glob` matches `**` and `{a,b}`, newest first, skipping `.git`, `node_modules`, `.waffle/worktrees` and similar.
- `grep` uses ripgrep, or grep when it is missing.
- `bash` runs `bash -c` in its own process group, 120s by default and 600s at most, and kills the group on timeout or cancel. With `background`, output goes to `sessions/<id>/background/`, the command becomes a job (`bg1`, `bg2`, …) and the agent is told when it ends. Stopping it sends SIGTERM to the group, then SIGKILL after two seconds.
- `web_search` exists only with a search key, and uses Exa, Brave or Tavily (`[web]` in settings). It spends as little as it can. On Exa a search is `lite`, the cheapest type, which returned the same top results as `auto` in our checks; `fresh` needs `auto`, since only it reads pages fetched within a day; `deep` runs Exa's deep search, at three times the price of `lite`, and the tool asks the model to set it only on request or after thin results on a hard topic. `domains`, `exclude_domains` and `after` narrow a search. Eight results by default; Exa prices up to ten at the base rate. Highlights are picked against the query, and Exa's notices are passed to the model. Brave maps `fresh` to its past-day filter and `domains` to `site:`; Tavily maps `deep` to its advanced search.
- `web_fetch` turns a page into Markdown and, with a question, has the `fast` model answer from it. It never contacts link-local addresses. PDFs, error pages, failed connections and near-empty pages go to the search backend's extractor, for public URLs only. Each page is kept for the session, so a second question about it costs no fetch.
- `skill_list` and `skill_load` read skills ([knowledge](knowledge.md)).
- `todo` is the checklist the user sees. `memory` changes notes on request and `recall` searches past notes, journal and sessions ([memory](memory.md)).
- `jobs` lists jobs, sends a message to an agent, or stops an agent or command ([turn](turn.md#subagents)).
- `agent` starts one of the listed agents ([turn](turn.md#subagents)).
- `sessions` shows the other live sessions in the repository, and `worktree` enters or leaves a worktree ([sessions and worktrees](worktrees.md)).

Tools from MCP servers implement the same interface ([mcp](mcp.md)); `tool.Source` names the server a tool came from.
