# Spikes - tests of the four design risks

## BLUF

This file gives the results of four tests that the design of aditor depends on, and of a later test for the chat of ADR-010.
All four passed on Debian 13 with podman 5.4.2, rootless, cgroups v2, and the systemd cgroup manager.
Two results changed the design.
The daemon must start each container in a systemd scope of its own.
A folder grant needs a shared mount in the user namespace of podman.

## Network through a socket

The test checks decision ADR-001.
A container ran with `--network none`, `--cap-drop=ALL`, and `no-new-privileges`.
The container mounted a host directory with the socket `egress.sock` read-only at `/run/aditor`.
The guest listened on `127.0.0.1:3128` in the container and piped each connection to the socket.
A proxy on the host answered on the socket and let only `example.com:443` through.

| Request from the container | Result |
|---|---|
| `curl https://example.com` with no proxy | No connection |
| `curl -x http://127.0.0.1:3128 https://example.com` | HTTP 200 |
| `curl -x http://127.0.0.1:3128 https://go.dev` | Refused by the proxy |
| `touch /run/aditor/x` | `Read-only file system` |
| `ln -sf /etc/passwd /run/aditor/ctl.sock` | `Read-only file system` |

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
