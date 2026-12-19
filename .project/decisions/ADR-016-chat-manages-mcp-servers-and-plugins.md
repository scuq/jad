---
id: ADR-016
title: Chat manages MCP servers and plugins
status: accepted
date: 2026-12-19
tags: [ai, guest, security]
superseded_by:
files: []
---

## Context
In the TUI, Claude Code offers plugins, has /mcp for the state and the OAuth sign-in of MCP servers, and asks before it starts a server of .mcp.json. The chat runs claude -p over stream-json (ADR-010). The spike in docs/spikes.md (Claude Code 2.1.353, fixture chat-spike-mcp.jsonl) shows: the plugin offers are TUI only and never come over stream-json. The control requests mcp_status, mcp_toggle, mcp_reconnect, mcp_authenticate, mcp_oauth_callback_url, mcp_set_servers and reload_plugins work, and claude sends an elicitation request when a server asks the user. claude -p starts every server of .mcp.json without approval, so a cloned repo runs its commands when a chat starts. Only disabledMcpjsonServers stops such a server; it works through --settings at start, and no control request releases it later. mcp_set_servers starts a server from its configuration while the chat runs.

## Decision
The browser may manage MCP servers and LSP plugins of a chat through new ChatCmd ops. The guest builds each control request and checks each server name against the last list of claude. Gate: the guest reads .mcp.json of the session directory and starts claude with all its server names in disabledMcpjsonServers through --settings. Before each reload_plugins it reads .mcp.json again and sends the names with apply_flag_settings. An approved server starts through mcp_set_servers with its configuration; the guest expands ${VAR} and ${VAR:-default} in it from the environment of the chat. The guest keeps approvals in approvals.json in its state directory as the session directory, the server name and the SHA-256 of its configuration, so a changed configuration needs a new approval. It does not read the approvals of the TUI. OAuth: the guest passes the authUrl of mcp_authenticate to the browser. The user pastes the redirect URL, and the guest accepts only http://localhost:PORT/ with the port of that sign-in. Elicitation requests stay open in the guest like can_use_tool. The browser answers accept with values for the properties of the schema only, decline or cancel. Add and remove: the guest runs claude mcp add-json and claude mcp remove with an argv, no shell, then reloads. A server that the user adds to the project scope is approved at once. Plugins: the guest offers a plugin of the marketplace claude-plugins-official only, if it declares lspServers, the repo has a file with one of its extensions, its command is on PATH, and claude plugin list does not list it. Install runs claude plugin install NAME@claude-plugins-official, then reloads. The audit log gets chat.mcp, chat.elicit and chat.plugin with the op and the server or plugin name, never a URL, header, environment value or elicitation answer.

## Consequences
A chat no longer starts a server of .mcp.json that the user did not approve. The TUI keeps its own dialog and its own approvals. An approved project server has the scope dynamic in claude. The guest shows it as project. Plugin install and remote servers need their hosts in the egress list of the repo. The shapes are pinned by chat-spike-mcp.jsonl and docs/spikes.md. A CLI change of them breaks the MCP panel, not the chat. The new ops are additive: a guest without them refuses them as an unknown op, so the protocol version stays.
