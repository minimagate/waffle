# MCP

`internal/mcp` brings in tools from Model Context Protocol servers listed under `[mcp.<name>]`.

## Connecting

`mcp.Start` connects to every server at once in the background, 30 seconds at most each, so startup never waits. The engine takes their tools with the first message (`Hub.Wait`), and waits longer only when a server is still connecting; failures show as notices. Headless `-guard` and `-print-prompt` skip MCP.

Two transports:

- **stdio**: `command` runs in its own process group, with `env` values expanded from the environment. Messages are JSON-RPC lines on stdin and stdout.
- **Streamable HTTP**: `url`, with `headers` and an optional key (`key_env` or `key_cmd`) sent as a bearer token. The server's session id is kept, and when the server forgets it, Waffle runs the handshake again and retries.

Both run the `initialize` handshake, then page through `tools/list`.

## Tools

Each server tool becomes `<server>_<tool>` (unsafe characters become `_`, 64 characters at most). `tools` limits which are taken. A tool is a **read** when the server marks it `readOnlyHint` or it matches `read`; otherwise it is **exec**, so the guard judges it unless `guard.allow` lists it or the user trusted it.

A call returns the text parts joined, resources with their URI, the first image as an image, or the structured content when there is nothing else, clipped like any tool output. `/tools` lists every tool by server, with each server's state.
