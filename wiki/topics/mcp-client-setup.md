---
title: MCP Client Setup
type: topic
sources: [doc:///mcp-setup.md, doc:///concept.md]
related: [entities/local-agent-mcp.md, entities/pairti-lens.md, topics/macos-native-integration.md]
updated: 2026-12-04
---

# MCP Client Setup

How to connect local CLI agents, bots, and cloud-hosted MCP clients to [[Local Agent MCP]] running inside [[Pairti Lens]] on macOS.

## Details

### Prerequisites and Connection Info
- Keep [[Pairti Lens]] running with the target note open. Switching tabs changes which note the client sees via `document` and `apply_edit`.
- Lens serves a local streamable HTTP endpoint on loopback using the running window's dynamic port and `/mcp` path, authenticated with a private bearer token.
- Retrieve credentials from the Lens menu-bar icon → **MCP connection** → **Copy address** and **Copy bearer token**.
- Recommended terminal setup avoids echoing the token to shell history or scrollback:
  ```sh
  read -r LENS_URL        # paste copied address
  read -rs LENS_TOKEN     # paste copied bearer token (hidden)
  export LENS_TOKEN
  ```

### Local CLI Clients
- **Codex CLI**:
  - Register: `codex mcp add lens --url "$LENS_URL" --bearer-token-env-var LENS_TOKEN`
  - Run `codex` from a shell with `LENS_TOKEN` exported (re-export in new shells) and verify with `/mcp`.
- **Claude Code**:
  - Register: `claude mcp add --scope user --transport http lens "$LENS_URL" --header "Authorization: Bearer $LENS_TOKEN"`
  - Verify config with `claude mcp get lens`, then check `/mcp` in a new Claude Code session. The `Authorization` header is persisted in user configuration.
- **Grok Build CLI**:
  - Register: `grok mcp add --scope user --transport http lens "$LENS_URL" --header "Authorization: Bearer $LENS_TOKEN"`
  - Verify tools (`document`, `apply_edit`) with `grok mcp list-tools lens`. The `Authorization` header is persisted in user configuration.
- **Local bots & other MCP-capable hosts**:
  - Check which process runs the bot's MCP client. If it runs Grok Build on the same Mac under the user's account, use the Grok Build CLI steps.
  - For other local MCP-capable hosts, select **streamable HTTP**, paste the Lens URL, set `Authorization: Bearer <token>`, and ask the bot to list its Lens tools.

### Cloud, Hosted, and Containerized Clients
Lens exposes only a local loopback endpoint on the Mac; remote or isolated hosts cannot reach it directly:
- **Claude.ai custom connectors**: Connect from Anthropic's cloud and require a reachable HTTPS service (see Anthropic's guide: `https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp`).
- **ChatGPT web**: Connects from OpenAI's cloud; eligible workspaces require an administrator to configure OpenAI's Secure MCP Tunnel supplying Lens's bearer header, then add the tunneled server as a custom MCP connection (see OpenAI's guide: `https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt`).
- **Hosted or containerized bots**: Containers and remote hosts have their own loopback interface and require an operator-managed private connection back to the Mac; configuration format depends on the bot host.

## Decisions & Tradeoffs
- **Loopback-only server with dynamic port and bearer token**: Keeps the desktop server local-only and avoids binding a fixed unauthenticated port, at the cost of requiring clients to copy the current running window's address/token and requiring a tunnel/HTTPS bridge for cloud-hosted clients.
- **Env-var vs persisted-header auth**: Codex CLI reads `LENS_TOKEN` from the launching shell environment (must be re-exported per shell), whereas Claude Code and Grok Build CLI persist the `Authorization: Bearer` header in user config.
- **Hidden terminal capture (`read -rs`)**: Prevents leaking the bearer token into terminal output or command arguments when preparing local shells.

## See Also
- [[Local Agent MCP]]
- [[Pairti Lens]]
- [[macOS Native Integration]]
