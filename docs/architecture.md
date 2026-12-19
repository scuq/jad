# Architecture - how the parts of jad work together

## BLUF

jad is one daemon on the host and one guest process in each repo container.
The daemon holds all policy and state, and the guest only executes what the daemon asks for.
The container has no network and no secret of its own: it reaches both only through sockets that the daemon owns.
The browser talks only to the daemon, and the content of a repo renders only on a second origin.
Read the threat model in `docs/threat-model.md` next.

## Parts

| Part | Runs as | Job |
|---|---|---|
| `jad daemon` | The systemd user unit `jad.service` | Registry, containers, egress proxy, secrets, folder grants, audit log, web interface |
| `jad-guest` | Process 1 of each container, or the systemd user unit `jad-host-ID` of a host repo | Terminal sessions, files, file watch, search, git, language servers, proxy port |
| `creds`, `request` | The same guest binary, under another name | Secret requests of a process in the container |
| The web client | A Svelte page in the browser | Repos, terminals, editor, network, secrets, folders, settings |
| `jad` commands | The user in a shell | The same actions as the page, through the control socket |

The daemon is the only trusted part.
It treats all data from a guest as untrusted input: paths, file names, terminal bytes, and language server messages.

## Sockets

The daemon makes a directory for each running repo below `$XDG_RUNTIME_DIR/jad/i/ID`.
The container mounts it read-only at `/run/jad`, so a process in the container cannot replace a socket.
The daemon listens on each socket, and the guest connects.

| Socket | Peer | Content |
|---|---|---|
| `ctl.sock` | The guest only | Frames of at most 1 MiB: requests, answers, events, and terminal bytes |
| `egress.sock` | Each process of the container, through the guest | One HTTP `CONNECT` request for each connection |
| `req.sock` | `creds` and `request` | One JSON line in each direction |
| `daemon.sock` | The commands of the user, mode 0600 | The control API under `/v1` |

The daemon accepts a connection on `ctl.sock` only from process 1 of the container of that repo.
It gets the process ID of the peer with `SO_PEERCRED` and compares it with `podman inspect`.
It records each refusal as `guest.refused` in the audit log.

A host repo (ADR-014) has no container.
On macOS, each repo is a host repo, and its guest is the launchd job `io.jad.host-ID` (ADR-015).
Its guest runs `jad-guest run-host RUNDIR WORKDIR` in the unit `jad-host-ID`, with the sockets in `$XDG_RUNTIME_DIR/jad/i/ID` and the repo as the work directory.
The daemon accepts `ctl.sock` only from the main process of that unit.
The directory `bin` there holds `creds` and `request`, first in the `PATH` of the sessions.
The guest takes the `PATH` of a login shell of the user, and it has no proxy port.

## Network

Each container runs with `--network=none`.
The guest listens on `127.0.0.1:3128` in the container and pipes each connection to `egress.sock`.
`HTTPS_PROXY` and `HTTP_PROXY` point there, and `NO_PROXY` names only loopback.

The daemon runs one proxy for each repo, so the socket names the repo.
For each `CONNECT` request, the proxy does these steps:

1. Find a rule of the repo for the host and port.
2. If there is no rule, hold the connection for up to 30 seconds and show the request to the user.
3. Resolve the name on the host.
4. Refuse loopback, the addresses of the host, multicast, and reserved ranges, and private ranges unless the rule has `--private`.
5. Dial the address that it checked, and record the connection in the connection log.

The daemon owns each tunnel, so a revoke or the end of a rule closes the open tunnels of that rule.

## Secrets and logins

The secret store is a JSON file of XChaCha20-Poly1305 ciphertexts on the host.
The key is a separate file of mode 0600.
The additional data of each ciphertext is the name of the secret, so a ciphertext under another name fails to decrypt.

A grant names one repo and one secret, and ends after a lifetime.
`creds get NAME` in the container asks `req.sock`, and the daemon answers with the value only while a grant is in force.
`request secret NAME` holds for an answer of the user, like an egress request.

The login of an agent is a secret too.
A repo uses its own login, else the login for all repos.
<!-- ste-lint: disable-next-line synonym-rotation -->
At the start of a `claude` or `codex` session, the daemon puts the value into the environment of that session only.
The kind `codex-chatgpt` is a file: the daemon writes it to `~/.codex/auth.json` in the container through the guest.
Codex refreshes that file, so the daemon copies a newer file of the same account back to the store.

## Files and editor

The guest opens `/work` with `os.Root`, so no path of the file API leaves the work directory.
A read gives the text and its SHA-256 hash.
A write carries the hash of the text that the editor read, and fails with the current text if the file changed since.
The guest watches `/work` with fsnotify and reports the changed paths to the daemon, which sends them to the page.

The guest runs `rg`, `git status`, `git show`, and the language servers with no shell.
Process 1 reaps orphans, so each of these processes is in a list that the reaper leaves alone.

The page relays each language server through its own WebSocket `/ws/lsp`.
The page answers the requests of a server itself and changes no file for a server.

## Folder grants

The daemon mounts a host folder into a running container with no restart.
The directory `~/.local/state/jad/repos/ID/folders` is a shared mount in the mount namespace of rootless podman.
The container mounts it at `/folders` with `rslave` propagation.
A grant is a bind mount below that directory through `podman unshare`, read-only before it attaches.
The host namespace does not see the mounts.

## Web interface

The daemon serves the page with TLS 1.3 and HTTP/2 on `127.0.0.1:7433`, signed by a local certificate authority (CA).
A login gives an `HttpOnly`, `Secure`, `SameSite=Strict` cookie.
The page has these WebSockets:

- `/ws` carries the state of each subscribed topic after each change.
- `/ws/term` carries the bytes of all terminals.
- `/ws/lsp` carries one language server.

The previews of Markdown files and images come from the next port, `7434`.
That origin has no session: a token in the path names the repo, and each page runs with a CSP `sandbox`.

## State

All state is on the host, in files of mode 0600, written to a temporary file and renamed.
The daemon reads it at its start and drops each rule and grant that ended while no daemon ran.
Then it finds the containers that run, opens their sockets, and the guests connect again.
A container and its terminal sessions continue through a restart of the daemon.

| File | Content |
|---|---|
| `~/.local/state/jad/repos.json` | The repos, their git mode, and the logins of their agents |
| `~/.local/state/jad/logins.json` | The logins of the agents for all repos |
| `~/.local/state/jad/egress.json` | The egress rules |
| `~/.local/state/jad/secret-grants.json` | The secret grants |
| `~/.local/state/jad/folder-grants.json` | The folder grants |
| `~/.local/state/jad/audit.jsonl` | The audit log, append only |
| `~/.config/jad/secret.key`, `secrets.json` | The key and the encrypted secrets |

## Decisions

The records below `.project/decisions/` give the reasons:

- ADR-001: the container has no network, and the daemon proxy is the only way out.
- ADR-002: the guest is process 1 and owns the terminals.
- ADR-003: policy and state live only on the host.
- ADR-004: secrets stay on the host until a grant. ADR-006 replaces it.
- ADR-005: the web login goes through PAM for the user of the daemon, or a one-time ticket.
- ADR-006: one AI login for all repos, and only the login is shared.
