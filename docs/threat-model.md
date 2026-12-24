# Threat model - what jad protects, from whom, and how

## BLUF

jad assumes that the agent in a repo container is hostile, for example after a prompt injection.
Such an agent can change its repo.
It reaches the network, secrets, host files, or another repo only through a grant of the user that ends.
`make integration` proves the main claims from inside a real container.
Some risks stay: an agent keeps what it read, and the daemon trusts the processes of its own user.

## Assets

- The files of the user on the host, outside the repo.
- The secrets in the store, and the logins of the agents.
- The network that the host reaches: the internet, the local network, and the services of the host.
- The other repos, their containers, and their agent logins.
- The session of the user in the web interface.
- The git configuration that git on the host runs, for example hooks.

## Attackers

| Attacker | Can do | Cannot do |
|---|---|---|
| An agent in a container | Run each program in the image, read and write its repo, call each socket in `/run/jad` | Run as root on the host, change the image, see the host file system |
| An agent in a host repo (ADR-014) | Each thing that the user can do: read and write all files of the user, use the network of the host, run each program | Run as root on the host. No control of jad applies to it |
| Content of a repo | Bring Markdown, images, and configuration of a language server or of git | Run in the origin of the web interface |
| A web site in the browser of the user | Send requests to `127.0.0.1` | Read the answers of another origin, send the session cookie |
| A program of another user on the host | Connect to `127.0.0.1:7433` | Read the files of the user or connect to `daemon.sock` |

A program that runs as the same user as the daemon is not an attacker in this model.
It can read the key file, the state, and the audit log, and it can use `daemon.sock`.

## Boundaries and controls

### Network

| Threat | Control | Test |
|---|---|---|
| The agent connects out directly | `--network=none`. No interface except loopback and no DNS | `no route out and no DNS` |
| The agent reaches a host that the user did not allow | The proxy holds an unknown target for an answer and refuses it after 30 seconds | `an unknown target waits`, `TestAskAllowDenyTimeout` |
| The agent reaches the daemon, the host, or the local network | The proxy refuses loopback and the host addresses always, and private ranges without `--private` | `loopback, the host address, and the UI port stay refused` |
| A name resolves to another address after the check | The daemon resolves the name itself and dials only the address that it checked | `TestAddressChecks` in `internal/egress` |
| A grant outlives the wish of the user | Each rule ends, and the end or a revoke closes the open tunnels | `its revoke cuts the open tunnel` |
| One answer opens a host for each repo | A rule for all repos needs its own action, Allow all repos or For all repos, and never comes from Allow. It has an end, takes no `stop`, and its revoke ends it for each repo. The audit log names each repo whose request it answered (ADR-027) | `TestRulesForAllRepos` in `internal/egress` |

### Sockets

| Threat | Control | Test |
|---|---|---|
| The agent replaces a socket with a link to a socket of the host | `/run/jad` is a read-only mount, and the daemon is the listener | `the socket directory is read-only` |
| The agent poses as the guest on `ctl.sock` | The daemon accepts only process 1 of the container, through `SO_PEERCRED`, and records each refusal. For a host repo, only the main process of its unit `jad-host-ID` | `a second process on ctl.sock is refused`, `TestHostRepo` |
| The agent opens a port of the container to the host | A forward starts only with an action of the user. The daemon dials only a port with a forward, and `fwd.sock` takes only process 1 of the container (ADR-023) | `a port of the container reaches the host only through a forward of the user` |
| A page of a dev server on the forward origin of the gateway uses the session | The API checks `Origin` on each change and each WebSocket. The gateway removes `__Host-jad` and `jad-fwd` from each request to the dev server and from each `Set-Cookie` of it | `TestGatewayForwards` in `internal/web` |
| The agent of one repo reaches the test container of another repo | The proxy routes the name of a test container only for its own repo. Port 22 leads to sshd, each linked port to itself, and each other port is refused (ADR-024) | `only the repo reaches its test container` |
| The agent gets capabilities for an attack on the kernel | A repo container has no capabilities. Only a test container that the user starts with the podman mode gets 10 capabilities and `/dev/fuse`, in its user namespace, without `SYS_ADMIN` and with `no-new-privileges` (ADR-026). The agent reaches them through ssh, so the mode opens more kernel code to it | `podman runs only in a test container with the podman mode`, `TestArgvNested` |
| The guest sends bad data | Frames of at most 1 MiB, and all data is untrusted input of the daemon | Unit tests of `internal/proto` and `internal/daemon` |

### Secrets

| Threat | Control | Test |
|---|---|---|
| The agent reads a secret with no grant | The daemon answers only during a grant for that repo and that secret | `a secret reads only during a grant of its repo` |
| A secret rests in the container | No ciphertext and no key go into the container. Only `creds get` and the session environment of a login carry a value. Exception: the `codex-chatgpt` login file rests in the home volume, because Codex reads a file | Same test, `TestCodexLoginFileGoesInAndNewerComesBack` |
| A copy of the store leaks | XChaCha20-Poly1305 with a key in a separate file of mode 0600 | Unit tests of `internal/secret` |
| One repo uses the agent login of another repo | Each repo has its own home volume. A login for all repos is shared on purpose: a repo that must not reach it gets its own login, which wins | `TestDefaultLoginServesReposWithoutOwnLogin` |
| A process in a repo container changes a login run | The run uses programs of the image below `/usr/local/bin`, a `PATH` of system directories, and an empty home directory. A process of the same user can still write into its terminal: the user logs in from a repo that they trust | `TestLoginRunStoresTheLoginForAllRepos` |
| One repo gives the other repos a login that it controls | The daemon takes a Codex login file back only if it names the same account and is newer. The audit log records a refusal | `TestCodexLoginFileGoesInAndNewerComesBack` |

### Host files

| Threat | Control | Test |
|---|---|---|
| The file API leaves `/work` | `os.Root` refuses `..`, absolute paths, and symlinks that lead out | `the file API refuses paths out of the work directory` |
| The agent plants a git hook that git on the host runs | The `guarded` git mode mounts `.git/hooks` and `.git/config` read-only. The file API never writes in `.git` | `guarded git mode keeps hooks and config read-only` |
| A folder grant reaches keys or the state of jad | The daemon resolves symlinks and refuses each folder that is, is in, or holds a denied directory. It also refuses a folder that holds a repo or is in the repo of the container | `TestCheck` in `internal/folder` |
| The agent of a repo changes another repo, or keeps access to it | A grant of another repo is read-only and has an end. The daemon refuses a writable or a permanent one (ADR-022) | `another repo shows read-only with an end, and never writable` |
| A read-only folder grant becomes writable | The mount is read-only before it attaches, and the daemon checks the flag after each mount | `a read-only folder grant cannot be changed` |

### Web interface

| Threat | Control | Test |
|---|---|---|
| Another site uses the session | `SameSite=Strict` cookie, and a check of `Origin` on each change and each WebSocket | Unit tests of `internal/web` |
| DNS rebinding | The daemon refuses each `Host` except `127.0.0.1:PORT` and `localhost:PORT` | Same tests |
| Repo content runs script with the session | No repo content renders as HTML in the origin of the web interface. Previews come from another port, with a CSP `sandbox` and no script | `TestPreview` in `internal/preview` |
| A plan of Claude runs script with the session | The plan preview renders on the preview origin with the same CSP, not in the web interface | `TestPreviewDoc` in `internal/preview` |
| The text of Claude runs script with the session | The chat renders Markdown as Svelte elements, never as HTML: raw HTML stays text, a link opens only an `https` URL, an image loads nothing, and a file link opens only a path in the repo without `..` | Unit tests of `web/src/lib/markdown.ts` |
| At the start of a chat, a cloned repo runs a command through its `.mcp.json` | The guest starts claude with each server of `.mcp.json` in `disabledMcpjsonServers`. Then it starts only the servers that the user approved. An approval holds the name and the SHA-256 of the configuration (ADR-016) | `TestMCPApproveStartsServerAndSurvivesRestart`, `TestMCPReloadGatesNewServers` |
| A page or an MCP server makes the guest send other input to claude | The guest builds each MCP control request itself. It takes a server name only from the last list of claude. It takes an OAuth redirect only to `localhost` with the port of the open sign-in. It takes an elicitation answer only for the properties of its schema | `TestMCPAuthAndCallback`, `TestChatElicit`, `TestCheckMCPAdd` |
| Answers to questions change another tool call | The guest adds answers only to an open AskUserQuestion request, and only the key `answers` | `TestChatAnswers` in `internal/guest` |
| A preview loads another site into the frame | The CSP `frame-src` of the page permits only the preview origin | Unit tests of `internal/web` |
| A language server changes files or runs commands | The page refuses `workspace/applyEdit` and renders hover text with no HTML and no command links | Unit tests of `web/src/lib/lsp.ts` |
| A password guess | PAM checks it, with a delay of 2 seconds and a growing lock after 5 failures | Unit tests of `internal/auth` |

## Risks that stay

- A process that read a secret can keep it after the grant ends.
- A process with an open file or its working directory in a folder keeps access after the grant ends.
- A process with a writable folder grant can replace a subdirectory with a symlink.
  A later grant of that subdirectory then follows the symlink.
- A preview token works for each program that knows it, until it ends after one hour.
- A port forward on `127.0.0.1` of the host has no login. Each process of the host can connect to it, also a process of another user.
- An agent changes its own repo, also a Makefile or a script.
  A person or a tool can run that file later on the host.
- The `read-write` git mode lets the agent plant hooks. Use it only for a repo whose hooks you check.
- A program that ignores `HTTPS_PROXY` has no network, and some tools fail with no clear reason.
- A restart of the daemon closes all open proxy connections.
- On macOS, each repo is a host repo (ADR-015). macOS has no boundary between a repo and the user. The daemon reads the peer process ID of `ctl.sock` through `LOCAL_PEERPID` and accepts only the main process of the launchd job `io.jad.host-ID`.
- A host repo has no boundary (ADR-014): its processes run as the user. The daemon gives it no stored login, and its guest refuses to read or write the home directory for the daemon (`TestHostRepo`). A user who adds a host repo accepts the risk of its content and its agents.
