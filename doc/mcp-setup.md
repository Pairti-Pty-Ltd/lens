# Connect a client to Lens on macOS

Open the note you want to work on and keep Lens running. Its MCP server offers
`document` to read the focused note and `apply_edit` to edit its buffer.
Switching tabs changes which note the client sees.

## Local clients: prepare your terminal

1. In Terminal, run `read -r LENS_URL`. From the Lens menu-bar icon, choose
   **MCP connection**, click **Copy address**, paste in Terminal, and press Return.
2. Run `read -rs LENS_TOKEN`. Click **Copy bearer token**, paste in Terminal,
   and press Return. The terminal hides the token as you paste it.
3. Run `export LENS_TOKEN` and use the same terminal for your client below.

Use the address from the running Lens window. It includes the current port
and the /mcp path. Keep the token private.

## Codex CLI

    codex mcp add lens --url "$LENS_URL" --bearer-token-env-var LENS_TOKEN
    codex

Start Codex from a shell that has LENS_TOKEN set. In a new shell, repeat
the token step. Use /mcp in Codex to check the connection.

## Claude Code

    claude mcp add --scope user --transport http lens "$LENS_URL" --header "Authorization: Bearer $LENS_TOKEN"
    claude mcp get lens

Claude Code saves the header in your user configuration. In a new Claude
Code session, use /mcp to check Lens. Claude.ai custom connectors connect
from Anthropic's cloud and require a reachable HTTPS service.
https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp

## Grok Build CLI

    grok mcp add --scope user --transport http lens "$LENS_URL" --header "Authorization: Bearer $LENS_TOKEN"
    grok mcp list-tools lens

Grok saves the header in your user configuration. Look for document and
apply_edit in the tool list.

## ChatGPT

ChatGPT web connects from the cloud. The loopback address above points to
this Mac. For an eligible workspace, ask an administrator to configure
OpenAI's Secure MCP Tunnel and ensure the connection supplies Lens's bearer
header. Then add the tunneled server as a custom MCP connection in ChatGPT.
Lens provides the local endpoint only. Workspace setup and authentication
options are described in OpenAI's guide:
https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt

## Grok bot and other bot hosts

Check which process actually runs the bot's MCP client. If it runs Grok
Build on this Mac under your account, use the Grok Build steps above. For
another local MCP-capable host, choose streamable HTTP, paste the Lens
address, and set the Authorization header to Bearer followed by a space
and the copied token. Ask the bot to list its Lens tools.

A hosted bot or a bot running in a separate container has its own loopback
address. Its operator needs a supported private connection to this Mac.
The bot's host determines the configuration format.
