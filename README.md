# aditor - isolated containers for AI agents, one per repo

## BLUF

aditor runs Claude Code, Codex, and a shell in one rootless podman container per repo, controlled by one daemon per user.
The daemon, the container lifecycle, the guest process that owns the terminals, and the egress proxy work from the command line.
A container reaches the network only through the daemon, with rules for each repo that end.
The web workbench and the secret store come next.
Build the image with `aditor image build` first.

## Usage

**aditor** **daemon**

**aditor** **install** [**--now**]

**aditor** **image build** [**--no-cache**] [**--tag** *ref*]

**aditor** **doctor**

**aditor** **status** | **ls**

**aditor** **add** *dir*

**aditor** **rm** [**--volumes**] *repo*

**aditor** **start** | **stop** | **sessions** *repo*

**aditor** **session** *repo* [**shell** | **claude** | **codex**]

**aditor** **egress** **ls** | **log** *repo*

**aditor** **egress** **allow** [**--for** *life*] [**--private**] *repo* *host*[**:***port*]

**aditor** **egress** **revoke** *repo* *rule*

**aditor** **egress** **requests**

**aditor** **egress** **answer** [**--for** *life*] *request* **allow** | **deny**

**aditor** **version**

*repo* is a repo ID or the directory of a repo.
*life* is `5m`, `15m`, `1h`, `stop`, or `permanent`.

## Description

The daemon runs as the systemd user unit `aditor.service`.
It keeps the list of registered repos and starts one container for each repo.
Each command except `daemon`, `install`, `image build`, `doctor`, and `version` sends a request to the daemon through its control socket.

A repo container gets these mounts:

| Path in the container | Source | Access |
|---|---|---|
| `/work` | The repo directory | Read and write |
| `/work/.git/hooks`, `/work/.git/config` | The same files on the host | Read-only, in the `guarded` git mode |
| `/home/aditor` | The volume `aditor-home-ID`, one for each repo | Read and write |
| `/scratch` | `~/.local/state/aditor/repos/ID/scratch` | Read and write |
| `/run/aditor` | The socket directory of the repo | Read-only |
| `/usr/local/bin/aditor-guest` | The guest binary | Read-only |

The container runs with `--network=none`, `--cap-drop=ALL`, `no-new-privileges`, and a limit of 4096 processes.

The guest `aditor-guest` is process 1 of the container.
It holds the terminal sessions, so a session continues when the daemon stops.
At its next start, the daemon finds the containers that run and opens their sockets again.
The daemon accepts a guest connection only from process 1 of the container of that repo.
It records each refused connection in the audit log.

### Egress

A container has no network interface except loopback, and no DNS.
The proxy variables point at `127.0.0.1:3128` in the container.
The guest forwards that port to the socket `egress.sock` of the repo, and the daemon serves the proxy on it.
The socket tells the daemon which repo connects.
The proxy takes `CONNECT` for any TCP connection and plain HTTP requests for `http://` URLs.
For ssh, the image sets `ProxyCommand aditor-guest connect %h %p`, so ssh uses the same rules.

A rule lets one repo reach one host and port:

- `example.com` is the host on port 443.
- `example.com:22` is one other port, and `example.com:*` is any port.
- `.example.com` is the domain and each subdomain.

Each rule has a lifetime: 5 minutes, 15 minutes, 1 hour, until the container stops, or permanent.
At the end, the daemon removes the rule and closes the open connections of that rule.
The default rules in `~/.config/aditor/egress-default.txt` apply to all repos.
They allow the API and the login hosts of Claude Code and Codex.

If no rule covers a connection, the connection waits up to 30 seconds for your answer.
`egress requests` shows the waiting connections, and `egress answer` allows or refuses one.
An allow adds a rule for the exact host and port.
After a refusal, the daemon refuses the same target for one minute without a new request.

The daemon resolves the host name and checks each address before it connects.
It refuses loopback, the addresses of the host, multicast, and reserved ranges.
It also refuses private and link-local addresses unless the rule has `--private`.
It connects to the address that it checked, so a second DNS answer cannot change the target.
`egress log` shows the last 500 connections of a repo, allowed and refused.
The audit log records each allow, answer, revoke, and expiry.

### Stop and start

`stop` stops and removes the container.
The home volume and the scratch directory keep their content for the next `start`.

## Options

`--now`
: With `install`, also enable and start the unit.

`--no-cache`
: With `image build`, build all layers again.

`--tag` *ref*
: With `image build`, the image reference. The default is `localhost/aditor:latest`.

`--for` *life*
: With `egress allow` and `egress answer`, the lifetime of the rule. The default is `15m`.

`--private`
: With `egress allow`, also let the rule reach private and link-local addresses, for a host in the LAN.

`--volumes`
: With `rm`, also remove the home volume and the scratch directory of the repo. The repo directory stays.

## Exit status

0
: The command succeeded.

1
: The command failed, or `doctor` found a failed check.

2
: The command line is not correct.

## Environment

`XDG_RUNTIME_DIR`
: Necessary. The sockets go into `$XDG_RUNTIME_DIR/aditor`.

`XDG_STATE_HOME`, `XDG_CONFIG_HOME`
: The base of the state directory and of the unit directory. The defaults are `~/.local/state` and `~/.config`.

## Files

`~/.local/state/aditor/repos.json`
: The registered repos, mode 0600.

`~/.local/state/aditor/audit.jsonl`
: The audit log, one JSON object for each line.

`~/.local/state/aditor/egress.json`
: The egress rules of the repos, mode 0600.

`~/.config/aditor/egress-default.txt`
: The default egress rules for all repos. The daemon makes it at its first start and reads it at each start.

`~/.local/state/aditor/guest/`
: The guest binaries, one file for each build.

`$XDG_RUNTIME_DIR/aditor/daemon.sock`
: The control socket, mode 0600.

`$XDG_RUNTIME_DIR/aditor/i/ID/ctl.sock`, `$XDG_RUNTIME_DIR/aditor/i/ID/egress.sock`
: The socket of the guest and the proxy socket of one repo.

`~/.config/systemd/user/aditor.service`
: The unit that `install` writes.

## Examples

Build the image, install the unit, and start a shell session in a repo:

```console
$ make install
$ aditor image build
$ aditor install --now
$ aditor add ~/src/example
0123456789ab /home/alice/src/example
$ aditor start ~/src/example
0123456789ab example running
$ aditor session ~/src/example shell
session 1 (shell) started
```

## Caveats

- No browser and no command can attach to a session yet. `sessions` shows that the session runs.
- A repo directory must be below your home directory, and it cannot be the home directory.
- A `.git` file of a worktree or a submodule gets no mount, so git does not work in that container.
- A program that ignores `HTTPS_PROXY` and `HTTP_PROXY` has no network.
- A restart of the daemon closes all open proxy connections. The rules stay.
- The connection log is in memory. A restart of the daemon clears it.
- Without linger, a logout stops the containers. `aditor doctor` shows the setting.

## See also

docs/spikes.md, podman-run(1), systemd-run(1)
