# Spikes - tests of the four design risks

## BLUF

This file gives the results of four tests that the design of jad depends on, and of later tests for the chat of ADR-010.
All four passed on Debian 13 with podman 5.4.2, rootless, cgroups v2, and the systemd cgroup manager.
Two results changed the design.
The daemon must start each container in a systemd scope of its own.
A folder grant needs a shared mount in the user namespace of podman.

## Network through a socket

The test checks decision ADR-001.
A container ran with `--network none`, `--cap-drop=ALL`, and `no-new-privileges`.
The container mounted a host directory with the socket `egress.sock` read-only at `/run/jad`.
The guest listened on `127.0.0.1:3128` in the container and piped each connection to the socket.
A proxy on the host answered on the socket and let only `example.com:443` through.

| Request from the container | Result |
|---|---|
| `curl https://example.com` with no proxy | No connection |
| `curl -x http://127.0.0.1:3128 https://example.com` | HTTP 200 |
| `curl -x http://127.0.0.1:3128 https://go.dev` | Refused by the proxy |
| `touch /run/jad/x` | `Read-only file system` |
| `ln -sf /etc/passwd /run/jad/ctl.sock` | `Read-only file system` |

A process in the container can connect to a socket on a read-only mount.
It cannot replace the socket.

## Terminal that survives the daemon

The test checks decision ADR-002.
The guest ran as process 1 of the container and held one pseudoterminal with `bash`.
It dialed `ctl.sock`, and dialed again after each disconnect.
A first host process set a shell variable through the terminal and then exited.
A second host process read the variable back: the shell and its state were the same.

`SO_PEERCRED` on the host gave the process ID of the peer in the host namespace.
For the guest, it was equal to `State.Pid` of `podman inspect`.
For a different process in the container, it was a different number.
Thus the daemon can tell the guest from all other processes in the container.

## Containers and a restart of the unit

A systemd user unit started a container with `podman run -d` and was then stopped.

| Start of the container | `KillMode` | Container after the stop |
|---|---|---|
| `podman run` | `control-group` | Stopped |
| `podman run` | `mixed` | Lost: systemd killed `conmon` |
| `podman run` | `process` | Runs, `conmon` stays in the cgroup of the unit |
| `systemd-run --user --scope podman run` | `control-group` | Runs, `conmon` is in a scope of its own |

The container is always in a `libpod-*.scope` of its own, but `conmon` is in the cgroup of the caller.
The daemon must start each container through `systemd-run --user --scope`.
The unit also sets `KillMode=process`, as a second protection.

## Folder mount into a container that runs

This command made a directory a shared mount in the user namespace of podman:

    podman unshare sh -c 'mount --bind DIR DIR && mount --make-shared DIR'

The container mounted it with `-v DIR:/grants:ro,rslave`.
A later `podman unshare mount --bind -o ro SOURCE DIR/NAME`, with a read-only remount, showed the folder in the container at once, read-only.
`podman unshare umount DIR/NAME` removed it.

- A folder grant with an end time needs no restart of the container.
- The shared mount is gone when the pause process of podman stops, for example after a restart of the host. The daemon must make it again before it starts a container.
- A process that has a file of the folder open keeps that file after the unmount.

## Claude chat over stream-json

The test checks decision ADR-010, for F038.
Claude Code 2.1.352 ran as `claude -p` with `--input-format stream-json`, `--output-format stream-json` and `--verbose`, on pipes in a repo container.
A small driver wrote JSON lines to stdin and read JSON lines from stdout.
The login was the `CLAUDE_CODE_OAUTH_TOKEN` of the daemon.
The output of the runs is in `internal/guest/testdata/chat-spike.jsonl`.

| Input or flag | Result |
|---|---|
| `--permission-prompts host` alone | A Write is refused at once: `permission_denied`, decision `reject`, source `config` |
| `--permission-prompt-tool stdio` added | A Write gives a `control_request` with subtype `can_use_tool`, and Claude waits |
| `control_response` with `behavior` `allow` and the `updatedInput` of the request | The Write runs |
| `control_response` with `behavior` `deny` and a `message` | The Write is not done, and Claude reads the message |
| `control_request` with subtype `set_permission_mode` | Answered with the new mode |
| `control_request` with subtype `interrupt` during a turn | The turn ends with `[Request interrupted by user]`, and the next message works |
| `--replay-user-messages` | Each message of the user comes back as a `user` line with `"isReplay":true` |
| No login in the environment | `Not logged in · Please run /login` |

- A chat needs `--permission-prompt-tool stdio`, a flag that `--help` does not list. Without it, a chat can do nothing that asks for a permission.
- A permission request carries `permission_suggestions`, for example `acceptEdits` for the session.
- A chat starts only with the login that the daemon gives a session of kind `claude`.

## F039: compose options and history

The test prepares F039.
Claude Code 2.1.352 ran on the host with the flags of F038 and `--replay-user-messages`, the model `haiku`, and the login of the host user.
The driver removed all `CLAUDE*` variables from the environment, so the CLI ran as entrypoint `sdk-cli`, as in a container.
The output of the runs is in `internal/guest/testdata/chat-spike2.jsonl`.
In that file, private values are replaced, long base64 data is cut, and repeated long lists are cut to three items.

### Control requests

| Request | Result |
|---|---|
| `initialize` with no other fields, before the first message | `success` with `commands`, `agents`, `models`, `account`, `current_permission_mode`, `claude_code_version`, `available_output_styles`, `fast_mode_state` and more. A second `initialize` also succeeds |
| `set_model` with `sonnet`, `opus`, `default`, `haiku` | `success` with the full id, for example `{"model":"claude-sonnet-5-5"}`. `default` gives `claude-opus-5-5` |
| `set_model` with the full id `claude-haiku-4-5` | `success`, `{"model":"claude-haiku-4-5"}` |
| `set_model` with an unknown name | `error`, `Model 'nonsense-model-x' not found`, `error_code` `not_found`, and the model that stays |
| `apply_flag_settings` with `{"effortLevel":"low"}`, also `medium`, `high`, `xhigh`, `max` | `success`. `get_settings` then shows the level in `applied.effort` |
| `apply_flag_settings` with `effortLevel` `auto` or an unknown word | `success`, but `applied.effort` does not change |
| `apply_flag_settings` with `{"effortLevel":null}` | `success`. The effort goes back to the default of the model, `medium` for Haiku |
| `update_settings` with source `localSettings` and `effortLevel` | `error`: `update_settings keys not allowed: effortLevel` |
| `set_max_thinking_tokens` with `0` or `null` | `success` with no body. `applied` does not change |
| `apply_flag_settings` with `{"ultracode":true}` | `success`. `applied.ultracode` and `applied.ultracodeRequested` are `true` |
| `apply_flag_settings` with `{"ultracode":null}` or `false` | `success`. `applied.ultracode` is `false` |
| `get_settings` | `effective`, `sources`, `served_settings_state` and `applied`: `model`, `effort`, `ultracode`, `ultracodeAvailable` and more |
| `get_context_usage` | `categories` with tokens, `totalTokens`, `maxTokens`, `percentage`, `gridRows` |
| `set_permission_mode` with `auto`, `plan`, `acceptEdits`, `default` | `success` with `{"mode":...}`, and a `system` line of subtype `status` with the new `permissionMode` |
| `set_permission_mode` with an unknown mode | `error`, `invalid_mode`, with the list `acceptEdits, auto, bypassPermissions, default, dontAsk, plan` |
| `set_permission_mode` with `bypassPermissions` | `error`, `bypass_not_launched`: the session did not start with `--dangerously-skip-permissions` |
| `generate_session_title` with `description` and `persist` `false` | `success`, `{"title":"Kiwi word memory"}`. With `persist` `true`, the transcript also gets an `ai-title` line |
| `rename_session` with `title`, `source` `host` and `session_id` | `success`. The transcript gets a `custom-title` line, and stdout gets a `system` line of subtype `session_title_changed` |

- Each model in `models` has `value`, `resolvedModel`, `displayName`, `description`, `supportsEffort`, `supportedEffortLevels`, `supportsAutoMode` and `supportsFastMode`. Older models have `overflow` `true`.
- Each `user` message makes a new `system` `init` line. Its `model` shows the result of `set_model`. It does not show the effort or ultracode.
- With ultracode on, the next turn gets a reminder that tells the model to use the Workflow tool for each substantive task. This can cost many tokens.
- An `assistant` line in the transcript records `effort` and `perTurnEffort`.

### Permission modes

| Test | Result |
|---|---|
| `set_permission_mode` `auto` in a running chat, then a Write | The Write runs with no `can_use_tool` request |
| `--permission-mode auto` at the start, then a Write | The Write runs with no `can_use_tool` request |
| `set_permission_mode` `plan`, then a task | Claude writes a plan file under `~/.claude/plans/` and asks with `can_use_tool` for `ExitPlanMode`, with `input.plan` and `input.planFilePath` |
| `deny` of `ExitPlanMode` | Claude does not do the task, and `result.permission_denials` names `ExitPlanMode` |

- In plan mode the turn ran on `claude-sonnet-5-5`, not on the selected Haiku.
- The `can_use_tool` request for `ExitPlanMode` carries `auto_mode_offered` and `requires_user_interaction`.

### Attachments

| Content block in the user message | Result |
|---|---|
| `{"type":"image","source":{"type":"base64","media_type":"image/png","data":...}}` | Works. The replay sends the block back with all of the data |
| A large PNG, 2.9 MB of base64 | Works. The replay sends back a smaller JPEG, 0.67 MB of base64 |
| An image with data that is not an image | The block becomes a text block `[Image could not be processed: ...]`. The turn works |
| `{"type":"document","source":{"type":"text","media_type":"text/plain","data":...},"title":"notes.txt"}` | Works. The replay sends the block back as is |
| `{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":...}}` | Works. The replay sends back all of the data |
| A second text block with the file in it | Works |

- The CLI saves each image of a message to `/tmp/claude-<uid>/<project dir>/<session id>/images/<n>.png`. The transcript then has an extra `user` line with `isMeta` `true` and the text `[Image: source: <path>]`.

### Transcripts and resume

| Test | Result |
|---|---|
| Path of a transcript | `~/.claude/projects/<project dir>/<session id>.jsonl`. The project dir is the working directory with each character that is not a letter or a digit replaced by `-` |
| `--resume <session id>` with `-p` and stream-json input | Works. Claude knows the old messages. The session id stays the same, and the CLI adds the new lines to the same file |
| Output of `--resume` before the first new message | Nothing. Stdout does not replay old messages, also not with `--replay-user-messages` |
| `--resume <session id>` without `-p` | Works the same way |
| `--resume <session id> --fork-session` | A new session id and a new file. The file starts with a `derived-from` line and a copy of the old messages |

- The lines of a transcript have a `type`. The types `user` and `assistant` have `uuid`, `parentUuid`, `sessionId`, `timestamp`, `isSidechain`, `cwd`, `gitBranch`, `version`, `entrypoint` and `message`. A `user` line also has `permissionMode` and `promptId`.
- A `user` line with `isMeta` `true`, or with only `tool_result` blocks, is not a message that the user typed.
- `parentUuid` can point to an `attachment` line. A history view takes the `user` and `assistant` lines in file order.
- Other types: `last-prompt` with `lastPrompt`, `ai-title` with `aiTitle`, `custom-title` with `customTitle`, `mode`, `cost-state`, `queue-operation`, `attachment`, `session-owner`, `derived-from`, `file-history-snapshot`, and records of API requests.
- With entrypoint `sdk-cli`, the CLI writes no `ai-title` by itself. With entrypoint `claude-vscode` it does. `generate_session_title` with `persist` `true` writes one.
- The VS Code extension takes the title of a chat in this order: `custom-title`, `ai-title`, `lastPrompt` of the last `last-prompt` line, `summary`, the first prompt.

### Agents and the prompt cache

A third run asked Claude to start a background agent on `haiku` and a foreground agent on `sonnet`.
The output is in `internal/guest/testdata/chat-spike-agents.jsonl`.

| Line | Result |
| --- | --- |
| `assistant` with a `tool_use` of `Agent` | The input has `description`, `subagent_type`, `model`, and `run_in_background` |
| `system` `background_tasks_changed` | The list of the background tasks, with `task_id`, `task_type` `local_agent`, and `description`. It can come before `task_started` |
| `system` `task_started` | `task_id`, `tool_use_id` of the `Agent` call, `is_backgrounded`, `subagent_type`, `task_type` |
| `assistant` and `user` with `parent_tool_use_id` | The messages of the agent. `message.model` is the model that answers |
| `system` `task_updated` | `patch.status`, as `completed` |
| `system` `task_notification` | `status`, `summary`, and `usage` with `total_tokens`, `tool_uses`, and `duration_ms` |
| `user` with a string that starts with `<task-notification>` | The notice of a background agent to Claude |
| `usage.cache_creation` of an `assistant` message | `ephemeral_1h_input_tokens` above 0 for the 1 hour cache of the chat; the agent wrote `ephemeral_5m_input_tokens` |
| `timestamp` of `assistant` and `user` lines | The time of the line, also in a replay |

## ADR-016: MCP servers and plugins in the chat

The test prepares F058 to F061.
Claude Code 2.1.353 ran on the host with the chat flags, the model `haiku`, and a small MCP server on stdio that sends an elicitation.
The output of the runs is in `internal/guest/testdata/chat-spike-mcp.jsonl`.
In that file, private values, paths, and URLs are replaced.

### MCP control requests

| Request | Result |
|---|---|
| `mcp_status` | `success` with `mcpServers`: `name`, `status`, `config`, `transport`, `scope`, `source`, `tools`, and `urlHost` for a remote server. The status is `connected`, `pending`, `failed`, `needs-auth` or `disabled` |
| `mcp_toggle` with `serverName` and `enabled` | `success` with no body. The change is for the session only |
| `mcp_reconnect` with `serverName` | `success` with no body |
| `mcp_toggle`, `mcp_reconnect` or `mcp_authenticate` with an unknown name | `error`, `Server not found: NAME` |
| `mcp_authenticate` for a server on stdio | `error`, `Server type "stdio" does not support OAuth authentication` |
| `mcp_authenticate` for a remote server with OAuth | `success` with `authUrl`, `callbackPort`, `state`, `requiresUserAction` and `callbackExpected`. The redirect goes to `http://localhost:PORT/callback` in the place where claude runs |
| `mcp_oauth_callback_url` with `serverName` and `callbackUrl` | claude checks the state and the code itself. A wrong state gives `error`, `Callback URL not accepted` |
| `mcp_set_servers` with `servers`, a map of name to configuration | `success` with `added`, `removed` and `errors`. The servers get the scope `dynamic`. Each call replaces the full set |
| `reload_plugins` | `success` with `commands`, `agents`, `plugins`, `mcpServers` and `error_count`. claude reads the MCP configuration files again |

- A server that `claude mcp add` writes while the chat runs starts only after `reload_plugins`.
- claude sends an `elicitation` control request with `mcp_server_name`, `message`, `mode` `form`, `requested_schema` and `property_order`. The answer `{"action":"accept","content":{...}}` reaches the server as it is. The answer can also be `decline` or `cancel`.
- `can_use_tool` for an MCP tool has `mcp_server` with `name` and `source`.

### Servers of .mcp.json

- claude `-p` starts every server of `.mcp.json` with no approval, also in a folder with no accepted trust dialog.
- `enableAllProjectMcpServers` `false` and `enabledMcpjsonServers` do not stop a server.
- `disabledMcpjsonServers` stops a server, in `.claude/settings.local.json` and in `--settings` at start.
- `apply_flag_settings` with `disabledMcpjsonServers` while the chat runs does not start a stopped server again. With a new name, it stops that server at the next `reload_plugins`.
- `mcp_set_servers` starts a stopped server of `.mcp.json` from its configuration.

### Plugins

- The offer of an LSP plugin and the plugin hints of a command-line tool come from the terminal interface only. stream-json never sends them.
- `claude plugin list --json` gives the installed plugins with `id`, `scope` and `enabled`.
- The catalog `~/.claude/plugins/marketplaces/claude-plugins-official/.claude-plugin/marketplace.json` gives `lspServers` for each LSP plugin, with `command` and `extensionToLanguage`.
- `claude plugin install NAME@claude-plugins-official` installs a plugin. `reload_plugins` loads it in a running chat.
