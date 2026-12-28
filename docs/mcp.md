# MCP

`internal/mcp` brings in tools from Model Context Protocol servers; `internal/auth` logs in to the ones that ask for OAuth.

## Where servers come from

- `[mcp.<name>]` in `~/.waffle/settings.toml`.
- `~/.waffle/mcp.json`, in the standard format: `{"mcpServers": {"name": {"command": "...", "args": [...], "env": {...}}}}` for a local server, `{"type": "http", "url": "...", "headers": {...}}` for a remote one.
- A repository's `.mcp.json`, in the same format. These belong to whoever wrote the repository, so each starts, or logs in, only after the user runs `/mcp enable <name>`, which trusts that exact entry (command, arguments, env, url and headers) for that checkout. Any change needs enabling again.

A name in settings wins over the same name in a file. `disabled = true` keeps a server listed but off. `${VAR}` in a url, header or argument is filled from the environment when the server connects; a header whose variable is unset is left out, so the server can ask for OAuth instead.

## Connecting

`mcp.Start` connects to every enabled server at once in the background, 30 seconds at most each, so startup never waits. The engine takes their tools with the first message (`Hub.Wait`), and waits longer only when a server is still connecting; failures show as notices. Headless `-guard` and `-print-prompt` skip MCP.

Two transports:

- **stdio**: `command` runs in its own process group, with `env` values expanded from the environment. Messages are JSON-RPC lines on stdin and stdout.
- **Streamable HTTP**: `url`, with `headers`, and a bearer token from `key_env` or `key_cmd`, else from an OAuth login. The server's session id is kept, and when the server forgets it, Waffle runs the handshake again and retries.

Both run the `initialize` handshake, then page through `tools/list`.

## OAuth

A remote server with no key that answers 401 shows as needing login. `/mcp login <name>` in the TUI, or `waffle mcp login <name>`, runs the MCP authorization flow:

1. Find the server's protected resource metadata from the `WWW-Authenticate` header, or the well-known paths, and from it the authorization server (the server's own origin when there is none).
2. Read the authorization server's metadata from its OAuth or OpenID well-known paths, falling back to `/authorize`, `/token` and `/register`.
3. Register Waffle as a client with dynamic client registration, unless `client_id` (and `client_secret`) are set for the server; a registration is reused while its loopback port is free.
4. Open the browser on the authorization endpoint with PKCE (S256), a state, the resource indicator and the scopes (`scopes`, else what the server asks for), and wait for the code on `http://127.0.0.1:<port>/callback`.
5. Exchange the code for tokens and keep them in `credentials.json`, tied to the server's url.

Waffle opens only https login pages and talks only to https endpoints (plain http only on the loopback), refuses a server whose metadata names tokens for another resource, and ignores any callback without its state. Tokens are refreshed shortly before they expire, and once more when a call gets a 401, under the credentials file's lock so two sessions never spend the same refresh token; when the refresh token is refused, the server needs login again. After a login or `/mcp enable` the server reconnects and its tools join the session. `/mcp logout <name>` forgets the token.

## Tools

Each server tool becomes `<server>_<tool>` (unsafe characters become `_`, 64 characters at most). `tools` limits which are taken. A tool is a **read** when the server marks it `readOnlyHint` or it matches `read`; otherwise it is **exec**, so the guard judges it unless `guard.allow` lists it or the user trusted it.

Every request carries the tool set, so a large server is paid for on every step: Linear and Attio together are about 228,000 tokens. While the servers' names, descriptions and schemas add up to 20,000 characters or less, they are sent whole. Above that, `internal/tool/external.go` sends two tools instead:

- `mcp_tools` lists every server tool's name in its description, and returns the description and input schema of the ones asked for: whole tools up to 60,000 characters, naming the ones left for another call.
- `mcp_call` runs one of them by name.

Loading a tool never changes the tool set, so the prompt cache holds. The loop unwraps `mcp_call` before anything else looks at it: the guard, trust, hooks, the screen and Ctrl+Y all see the real tool, its arguments and its effect. The session log keeps the call as the model made it. A subagent's `tools` list takes the real names, and its own set is measured the same way.

A call returns the text parts joined, resources with their URI, the first image as an image, or the structured content when there is nothing else, clipped like any tool output. `/tools` and `/mcp` list every tool by server, with each server's state: connected, needs login, off, or failed.
