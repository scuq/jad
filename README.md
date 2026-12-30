<p align="center"><img src="web/public/favicon.svg" alt="The jad logo" width="96"></p>

# jad - isolated containers for AI agents, one per repo

## BLUF

jad runs Claude Code, Codex, and a shell in one rootless podman container per repo.
A container reaches the network, secrets, and host folders only through grants of the daemon.
The web interface on `127.0.0.1:7433` shows repos, terminals, and an editor.
On Linux, a gateway lets each user in `jad-users` log in from the network (ADR-019).
A host repo has no sandbox, and macOS runs host repos only (ADR-014, ADR-015).
To install or upgrade, run the install command in Examples.

## Usage

**jad** **daemon** [**--listen** *addr*] [**--pam-service** *name*]

**jad** **open** [**--print**] [**--tab**] [**--browser** *name*] [**--json**]

**jad** **install** [**--now**] [**--desktop=false**] [**--linger=false**] [**--trust=false**] [**--image** *mode*]

**jad** **gateway install**

**jad** **gateway** [**--config** *file*]

**jad** **login-helper** [**--pam-service** *name*]

**jad** **image build** [**--no-cache**] [**--tag** *ref*]

**jad** **image init**

**jad** **doctor**

**jad** **janitor** [**--days** *n*] [**--json**]

**jad** **janitor clean** [**--safe**] [**--days** *n*] [**--yes**] [*id* ...]

**jad** **status** | **ls**

**jad** **add** [**--host**] *dir*

**jad** **rm** [**--volumes**] *repo*

**jad** **start** | **stop** | **sessions** *repo*

**jad** **session** *repo* [**shell** | **claude** | **codex**]

**jad** **egress** **ls** | **log** *repo*

**jad** **egress** **ls** **--all**

**jad** **egress** **allow** [**--for** *life*] [**--private**] *repo* | **--all** *host*[**:***port*]

**jad** **egress** **revoke** *repo* | **--all** *rule*

**jad** **egress** **extend** [**--for** *life*] *repo* | **--all** *rule*

**jad** **egress** **share** *repo* *rule*

**jad** **egress** **requests**

**jad** **egress** **answer** [**--for** *life*] [**--all**] *request* **allow** | **deny**

**jad** **secret** **ls**

**jad** **secret** **set** *name*

**jad** **secret** **rm** *name*

**jad** **secret** **grants** [*repo*]

**jad** **secret** **grant** [**--for** *life*] *repo* *name*

**jad** **secret** **revoke** *repo* *grant*

**jad** **secret** **extend** [**--for** *life*] *repo* *grant*

**jad** **login** **ls** *repo*

**jad** **login** **set** *repo* *agent* *kind* *secret*

**jad** **login** **rm** *repo* *agent*

**jad** **login** **defaults**

**jad** **login** **setup** *agent* *kind*

**jad** **login** **import-codex**

**jad** **login** **default** *agent* *kind* *secret*

**jad** **login** **default rm** *agent*

**jad** **folder** **ls** *repo*

**jad** **folder** **grant** [**--for** *life*] [**--write**] *repo* *dir*

**jad** **folder** **revoke** | **extend** [**--for** *life*] *repo* *grant*

**jad** **port** **ls** *repo*

**jad** **port** **add** [**--host-port** *n*] *repo* *port*

**jad** **port** **rm** *repo* *port*

**jad** **test** **ls** [*repo*]

**jad** **test** **start** [**--for** *life*] [**--port** *n*]... [**--podman**] *repo*

**jad** **test** **extend** [**--for** *life*] *test*

**jad** **test** **end** *test*

**jad** **git-mode** *repo* **read-only** | **guarded** | **read-write**

**jad** **skills** *repo* **on** | **off**

**jad** **chat-mode** *repo* **default** | **acceptEdits** | **plan** | **auto**

**jad** **secret** **requests**

**jad** **secret** **answer** [**--for** *life*] *request* **allow** | **deny**

**jad** **version**

*repo* is a repo ID, the name of one repo, or the directory of a repo.
*life* is `5m`, `15m`, `1h`, `stop`, or `permanent`.

## Description

The workbench shows the repos, the files, the editor, and the sessions of the selected repo:

![The workbench with the repo list, the file tree, README.md in the editor, and a Claude chat](docs/images/workbench.png)

The command palette, Ctrl+Shift+P, finds the commands, the repos, and the layouts:

![The command palette with the session commands](docs/images/palette.png)

The daemon runs as the systemd user unit `jad.service`.
The installer sets up the unit, linger, and the image, and needs rootless podman, systemd, and glibc 2.31 or newer.
On macOS, the daemon runs as the LaunchAgent `io.jad.daemon`, and the section macOS gives the differences.
It keeps the list of registered repos and starts one container for each repo.
Each command except `daemon`, `install`, `image build`, `image init`, `doctor`, and `version` sends a request to the daemon through its control socket.

A repo container gets these mounts:

| Path in the container | Source | Access |
|---|---|---|
| `/work` | The repo directory | Read and write |
| `/work/.git/hooks`, `/work/.git/config` | The same files on the host | Read-only, in the `guarded` git mode |
| `/work/.git` | The same directory on the host | Read-only, in the `read-only` git mode |
| `/home/jad` | The volume `jad-home-ID`, one for each repo | Read and write |
| `/scratch` | `~/.local/state/jad/repos/ID/scratch` | Read and write |
| `/run/jad` | The socket directory of the repo | Read-only |
| `/folders` | `~/.local/state/jad/repos/ID/folders`, with a mount for each folder grant | Read-only, a writable grant is writable |
| `/usr/local/bin/jad-guest` | The guest binary | Read-only |

The container runs with `--network=none`, `--cap-drop=ALL`, `no-new-privileges`, and a limit of 4096 processes.
It runs with `label=disable`, so on a host with SELinux, such as RHEL or Fedora, the container has no SELinux confinement (ADR-021).
The mounts come from your home directory, and SELinux does not let a container run or read files with those labels.

The git mode of a repo sets what the container can change in `.git`:

- `read-only`: the container reads `.git` and cannot commit.
- `guarded`: the container commits, but `.git/hooks` and `.git/config` are read-only. So the container cannot plant a hook or a config entry that git on the host runs later. This is the mode of a new repo.
- `read-write`: the container changes all of `.git`.

`jad git-mode` and the Settings view change the mode, and the audit log records each change.
The daemon makes each container again at its start, so the new mode applies at the next start.
Until then, `jad git-mode` and the Settings view show the mode of the container that runs.

### Skills

Each container gets the skills of the host, read-only (ADR-009):

| Host | Container | Agent |
| --- | --- | --- |
| `~/.claude/skills` | `/skills/claude`, linked from `~/.claude/skills` | Claude Code |
| `~/.agents/skills` | `/skills/agents`, linked from `~/.agents/skills` | Codex |

The daemon mounts a host directory only if it exists at the start, and resolves a symlink of the directory then.
A change of a skill on the host shows at once in each container that runs, and no container can change a skill.
The guest makes the links in the home directory at its start, as the agent user.
It leaves a directory or a link of the agent in that place, and says so in the log of the container.
A link inside a skill that leads outside the skills directory does not resolve in the container.
Codex writes its own skills into `~/.codex/skills`, so that directory stays in the home volume of each repo.
Put the skills for Codex in `~/.agents/skills` on the host.

The mount is on for each repo.
`jad skills REPO off` and the Settings view turn it off, at the next start of the container.

Each container also gets the skill `jad`, which tells the agents how the container works (ADR-025).
It names what an agent can do and what it cannot do, such as sudo or podman.
It also names what the agent must ask you for, such as an egress rule or a secret.
The guest has the text, and writes it at each start of the container:

- For Codex, to `~/.codex/skills/jad`.
- For Claude Code, as the plugin `~/.local/share/jad/claude-plugin`. The guest adds `--plugin-dir` with it to each `claude` and `chat` session, so Claude Code shows the skill as `jad:jad`.

The skill is there also with the host skills off.
A `claude` that you start in a shell session gets no plugin.
A host repo gets no skill.

jad replaces aibox, so the guest turns off the skills of aibox in a repo (F091).
At each start of the container, it looks for a skill in `/work/.claude/skills` and `/work/.agents/skills` whose directory name, name, or description has the word aibox.
It turns such a skill off in the home volume, and the files of the repo stay as they are:

- For Claude Code, it sets the name to `off` in `skillOverrides` of `~/.claude/settings.json`. It does not change an entry that you set.
- For Codex, it writes an entry with `enabled = false` in a block of jad at the end of `~/.codex/config.toml`.

When the skill is gone from the repo, the guest removes its own entries at the next start.
The log of the container names each skill that the guest turned off.

The guest `jad-guest` is process 1 of the container.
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
For ssh, the image sets `ProxyCommand jad-guest connect %h %p`, so ssh uses the same rules.

A rule lets one repo reach one host and port:

- `example.com` is the host on port 443.
- `example.com:22` is one other port, and `example.com:*` is any port.
- `.example.com` is the domain and each subdomain.

Each rule has a lifetime: 5 minutes, 15 minutes, 1 hour, until the container stops, or permanent.
At the end, the daemon removes the rule and closes the open connections of that rule.
`egress extend` gives a rule of a repo a new lifetime, counted from now.
The default rules in `~/.config/jad/egress-default.txt` apply to all repos.

A rule for all repos lets each repo reach its target (ADR-027).
Unlike a default rule, it has an end, a revoke, and entries in the audit log:

- Allow all repos on a request makes such a rule. The waiting requests of the other repos for the same target then continue too.
- For all repos on a rule of a repo makes it a rule for all repos, with the same end.
- `--all` in place of the repo lists, allows, revokes, and extends the rules for all repos.

A rule for all repos takes `5m`, `15m`, `1h`, or `permanent`, but not `stop`, because no single container ends it.
A connection uses a rule of its repo first, then a rule for all repos, then a default rule.
The Network view shows the rules of the repo, the rules for all repos, and the default rules in three groups.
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

### Secrets

The secret store keeps named secrets encrypted on the host, in `~/.config/jad/secrets.json`.
The cipher is XChaCha20-Poly1305 with a random 32-byte key in `~/.config/jad/secret.key`.
The daemon makes the key at its first start.
The name of each secret is part of the authenticated data, so a ciphertext under another name does not decrypt.
At start, the daemon decrypts each secret once and stops with an error if the key does not fit.

`secret set` reads the value from stdin and removes one line end at the end.
On a terminal, it asks for the value and does not show it.
A value never goes on the command line, in a URL, or in a log.
`secret ls` shows the names, the sizes, and the time of the last change, never a value.
A name has 1 to 64 characters of `A-Z`, `a-z`, `0-9`, `.`, `-`, and `_`, and does not start with a dot.

A grant lets one repo read one secret until its end.
The lifetimes are the same as for egress rules.
A repo has one grant for each secret at most, and a second grant gives the first one a new end.
`secret rm` also removes all grants of the secret.
The audit log records each change, grant, request, answer, revoke, read, and expiry, without the value.

In the container, `creds get NAME` prints the value of a secret to stdout.
It works only while a grant for the repo of the container is in force.
Without a grant, it exits with status 1, also for a name that is not in the store.
`request secret NAME` asks you for a grant and waits up to 30 seconds for the answer.
`secret requests` shows the waiting requests, and `secret answer` allows or refuses one.
An allow adds a grant with the lifetime of `--for`.
After a refusal, the daemon refuses the same request for one minute without a new request.

Both commands talk to `req.sock`, a socket of the daemon for each container, on the read-only mount `/run/jad`.
No ciphertext and no key goes into the container.

### Host folders

A folder grant shows a host directory in the container at `/folders/NAME`, also in a container that runs.
NAME is the base name of the directory, and a second directory with the same base name gets `-2`.
The grant is read-only unless you give `--write`.
It ends like an egress rule: after `5m`, `15m`, or `1h`, at the stop of the container, or never.
The default of `jad folder grant` is `1h`.
At the end of a grant or a revoke, the daemon removes the folder from the container.
The audit log records each grant, refusal, revoke, and end.

The daemon refuses a directory that:

- Is not strictly below the home directory.
- Is, or is in, the repo of the container itself, or holds the directory of a registered repo.
- Is, is in, or holds `~/.ssh`, `~/.gnupg`, `~/.password-store`, `~/.aws`, `~/.kube`, `~/.docker`, `~/.config/containers`, `~/.config/systemd`, `~/.config/autostart`, `~/.local/share/containers`, `~/.local/share/keyrings`, `~/.claude`, `~/.codex`, `~/.agents`, or a directory of jad.

The daemon resolves symlinks before the checks.

A grant can name the directory of another registered repo, or a directory in it (ADR-022).
Such a grant is always read-only, and it always has an end: `5m`, `15m`, `1h`, or `stop`.
The daemon refuses `--write` and `permanent` for it.
During the grant, the agent of the container reads each file of the other repo, also `.git` and files with secrets.
In the web interface, the Share button of a repo row makes these grants for the containers that you select.
With "also reads the selected repos", it makes the grants in both directions.
It mounts the directory through `podman unshare` in the mount namespace of rootless podman, so the host does not see the mount.
The directory of the folder mounts of a repo is a shared mount there, and the container mounts it with `rslave` propagation.
So a new grant shows in the container at once, with no restart.
A read-only mount gets its flag before it attaches, because a later remount does not reach the container.
The daemon checks the flag after each mount and ends the grant if the mount is writable.

### Login of the agents

Each repo has its own home volume with the settings and the history of its agents.
Without a login setting, Claude Code and Codex ask for a login in the container, and keep it in the home volume of the repo.

A login for all repos lets you log in one time.
Only the login is shared, not the home volume.
To log in with a Claude or ChatGPT subscription, select a running repo, open the Secrets view, and click Log in for the agent.
The login runs in a terminal in the container of that repo, and the Secrets view shows its steps:

- For Claude, it runs `claude setup-token`. Open the sign-in page, log in, and paste the code of the page into the field.
- For Codex, it runs `codex login --device-auth`. Open the sign-in page and type the code that the view shows.

The view shows a link only to the sign-in hosts of the agent: `claude.ai`, `claude.com`, `platform.claude.com`, and `console.anthropic.com`, or `auth.openai.com`.
Cancel ends the run, and Show the terminal opens it in the agent panel.

The run uses `/usr/local/bin/claude` or `/usr/local/bin/codex` of the image.
It has a `PATH` of system directories and an empty home directory.
The terminal keeps a width of 1000 columns, so the link and the token each stay on one line.
When the run ends, the daemon reads the token or the Codex login file from the output.
It stores it as the login for all repos.
It then removes the session, so no copy of the output stays.
If the output has no login, the session stays, so you can read why.
A process in the container can write into the terminal of the run, so log in from a repo that you trust.

Instead of a run, the same section and the command line take a token, a key, or a login file:

- For Claude Code, run `claude setup-token` on the host, then `jad login setup claude claude-token`, and paste the token.
- For Codex with a ChatGPT login, run `codex login` on the host, then `jad login import-codex`. It reads `$CODEX_HOME/auth.json` or `~/.codex/auth.json`.
- For an API key, run `jad login setup claude anthropic-key` or `jad login setup codex openai-key`.

`login setup` reads the value from a prompt with no echo, or from standard input.
It stores the value as the secret `login-`*agent* and makes it the login of the agent for all repos.
`login default` names a secret of the store for all repos instead, and `login defaults` lists the settings.

`login set` gives an agent of one repo its own login from a secret of the store.
An own login of a repo wins over the login for all repos.
An agent in each repo can read the shared login.
So give a repo its own login if an agent in it must not reach the shared login.

At the start of a `claude`, `chat`, or `codex` session, the daemon decrypts the secret. A `chat` session gets the login of `claude`.
A login of an environment kind goes into the environment of that session only.
A `shell` session gets no login.
The settings are on the host, so no file in a repo can change them.
*kind* is one of these:

- `claude-token`: a token from `claude setup-token`, as `CLAUDE_CODE_OAUTH_TOKEN`. The daemon also writes `~/.claude.json` with the first start marked as done, if the file is missing.
- `anthropic-key`: an Anthropic API key, as `ANTHROPIC_API_KEY`.
- `openai-key`: an OpenAI API key for Codex, as `OPENAI_API_KEY`.
- `codex-chatgpt`: the Codex login file of a ChatGPT login, as `~/.codex/auth.json` in the container.

Codex changes its login file when it refreshes the login.
So for `codex-chatgpt`, the daemon copies a newer login file from a container to the store.
It does so at the start and at the end of a codex session, and every 5 minutes.
It takes a file only if it is newer and names the same account, and the audit log records each refused file.
A codex session that runs while another container refreshes the login can fail at its own next refresh: start a new session.
The login file stays in the home volume of each container that ran codex.
A container that an older build of jad started has no copy function: restart it once.

If the secret of a login is not in the store, the session does not start, and the error names the secret.
The audit log records the name of the secret for each session start, never the value.

### Files of a repo

The guest reads and writes the files of `/work` for the web interface.
Each path is relative to `/work`, and the guest opens it through `os.Root`.
So an absolute path, `..`, and a symlink that leads out of `/work` fail.
The guest reads only UTF-8 text files up to 512 KiB, and does not write in `.git`.

A write carries the SHA-256 of the text that the editor read.
If the file changed since that read, the write fails with the current hash, and the file stays as it is.
Else the guest writes a temporary file, syncs it, and renames it over the old file, with the old mode.
The audit log records each write with its path and size.

The guest watches `/work` without `.git` and `node_modules`, and reports the changed paths after 100 ms without a change.
The page gets them through the topic of the files of the repo.

The guest also runs `git status` and `git show HEAD:PATH` in `/work` for the editor.
git runs only in the container, never on the host, with `core.fsmonitor` off and no optional locks.
`git show` gives a file of HEAD up to 512 KiB, and only UTF-8 text.

### Web interface

The daemon serves the web interface at `https://127.0.0.1:7433` with TLS 1.3 and HTTP/2.
A local certificate authority (CA) in `~/.config/jad/tls` signs the server certificate.
The daemon makes the CA at its first start.
The CA can sign only for `localhost`, `127.0.0.0/8`, and `::1`.
`jad install` makes the CA and trusts it in the NSS database of Chromium (`~/.pki/nssdb`) and in each Firefox profile, with `certutil`.
Without `certutil` (`libnss3-tools`, `nss-tools`, or `nss`), or for another browser, trust `ca.pem` one time yourself, as the Examples show.
`jad doctor` checks the trust in Chromium.

There are two ways to log in:

- Type the password of your user account. The daemon checks it through PAM, with the service `jad`.
- Run `jad open`. It gets a one-time link from the daemon and opens it in the browser. The link works one time, within 60 seconds.

Both give a session cookie that is valid for 12 hours or until you log out.
A restart of the daemon ends all sessions.
After 5 failed passwords, the daemon refuses each login for 30 seconds, and each more failure doubles that time, up to 15 minutes.
Each failure also waits 2 seconds before the answer.
The audit log records each login and each refusal, with no password and no ticket.

The daemon refuses a request with a `Host` other than `127.0.0.1:PORT` or `localhost:PORT`, so another site cannot use DNS rebinding.
It also refuses a request that changes state or opens a WebSocket, unless its `Origin` is the origin of the page.
The page can run only scripts from the daemon: the Content Security Policy (CSP) permits no inline script, no `eval`, and no other host.
It permits inline styles, because the terminal and the editor position their text with them.

The page has two WebSockets.
`/ws` sends the state of each subscribed topic after each change.
The topics for all repos are the repos, the egress and secret requests, and the secrets.
The topics of each repo are its rules, log, grants, folders, files, and sessions.
`/ws/term` carries the terminals of all repos.
The daemon keeps the last 512 KiB of output of each session, so a page that attaches again gets the screen back.
After a restart of the daemon, each guest sends its buffer again.

The page has a rail with all repos and the state of their containers.
For the selected repo, it shows a tab for each session and starts a new `shell`, `claude`, or `codex` session.
A click on + starts the session kind that the + menu marks under "A click on + starts". The default is `claude`.
A long press or a right click on + opens the menu.
A new session gets the focus.

Claude runs as its terminal UI or as a chat.
Claude as a chat, in the + menu or the command palette, chooses which one + claude starts. The page keeps the choice.
A chat session runs `claude -p` with stream-json input and output on pipes (ADR-010).
The chat view shows your messages and the text of Claude as it streams.
It also shows a row for each tool call, and a prompt with Allow and Deny for each permission request.
The text of Claude renders as Markdown: headings, lists, tables, links, inline code, and code blocks with colors and a copy button.
Raw HTML in the text stays text, a link opens only an `https` URL, and an image shows only its alt text.
A file name of the repo in the text, as `src/app.ts:12`, opens the file in the editor at that line.
A tool row shows the tool and the short command in grey, at the indent of the text of Claude.
A shell command shows without a label or an icon, and an agent shows its icon and its description.
An amber spinner marks a call that runs, and a red icon and a red bar mark a failed call.
Select it to see the arguments, the output, the time, and the exit code when Claude gives them.
Each call is collapsed. A failed call also shows the first two lines of its error under the row.
A click on these lines opens the row with all of the output.
Two or more successful calls of one tool in a row show as one row.
Under each turn, the chat shows the time and the tokens in and out.
The tooltip gives the cache reads and writes, the cost, and the number of requests.
The header of the chat shows the version of Claude Code, the model, the effort, and the plan.
It stays at the top while the output scrolls.
Its buttons show the agents that run and the count of all agents, the loaded skills of the available skills, and the MCP servers.
Agents opens the agent map.
Skills lists the skills that the chat can use, and marks the skills that Claude loaded in this chat first.
While a turn runs, a row under the buttons shows the skills that Claude loaded in this turn and the agents that run, each with a pulsing green icon.
An agent leaves the row when it ends, and a skill leaves it when the turn ends.
Its tooltip gives the working directory.
Enter sends, Shift+Enter starts a new line, and Esc or Stop interrupts Claude.
The message box grows with its text, and the tooltip of the box lists the keys.
Claude reads a message when the current step of its turn ends.
Until then, the chat shows the message dimmed, with "Waiting for Claude".
If Claude does not go on, press Esc to stop the turn.

A side question asks Claude about the chat while the chat goes on.
Type `/btw` and the question, for example `/btw which file has the parser?`.
The guest runs a second `claude -p` on a copy of the conversation, with no tools, no MCP servers, and no hooks.
That copy is not saved, and the answer does not go into the chat.
The answer opens in a tab of its own above the chat, with its cost.
In that tab, the message box asks the next side question.
The × closes the tab, and a reload of the page shows the side questions again until the chat ends.
Each side question reads the whole conversation again, so it can cost as much as a long message.
At most four side questions run at the same time, each for at most 5 minutes.
The chat follows new output only while it shows the end. When you read older messages, it stays in place and shows Jump to latest.
Each chat keeps its scroll position when you switch sessions.
A message of yours or a text of Claude has a copy button on hover or keyboard focus.
The mode button under the message box opens the mode menu (ADR-011).
It sets the permission mode:

- Manual asks before edits and most commands.
- Accept edits edits project files without asking.
- Plan explores and presents a plan before it edits.
- Auto runs what Claude judges lower-risk and blocks the rest.

The chat offers no mode that skips the prompts: the guest refuses `bypassPermissions` and `dontAsk`.
A new chat starts in the mode of its repo, Auto by default.
`jad chat-mode REPO MODE` and Mode of new chats in the Settings view change it, and the audit log records each change.
The mode applies to the next chat, also to a resumed chat.
Shift+Tab in the message box goes to the next mode, and Alt+P switches between Plan and Auto.
When Claude presents a plan, Approve plan lets it start and Keep planning sends it back.
Open preview shows the plan rendered as Markdown in a dialog, from the preview origin.
The daemon keeps the text of that preview in memory for one hour.
It never becomes a file of the repo.
When Claude asks questions (AskUserQuestion), the chat shows a card with the options of each question.
Pick one option, or more for a question with multiple choice, or type your own answer in Other, then select Answer.
An option with a preview shows it beside the options.
Skip tells Claude that you did not answer.
An option that Claude recommends has the mark Recommended.
After the answer, the card collapses to the question and the answer.
Select it to see all options again.
The MCP button in the header of the chat opens the list of MCP servers (ADR-016).
It shows the connected servers and all servers, for example MCP 3/4.
The button is amber if a server needs a sign-in or an approval, and red if a server failed.
For each server, the list shows the state, the scope, the transport, the command or the host, and the number of tools.
Turn off, Turn on, and Reconnect change a server for this chat only.
Remove removes a server of the scope local, user, or project from the configuration of Claude Code.
Add a server writes a new server with `claude mcp add-json`, in the scope local, project, or user.
A chat does not start a server of `.mcp.json` of the repo until you approve it, because the server runs its command in the chat.
The list shows such a server as Approval necessary, with its full command or URL.
Approve and start starts it, and the next chats of the repo also start it.
If its configuration in `.mcp.json` changes, the server needs a new approval.
The terminal UI keeps its own approvals.
To sign in to a server with OAuth, click Sign in, then open the sign-in page.
After the sign-in, the browser shows an error page on `localhost`, because Claude Code waits for the redirect in the container.
Copy the address of that page into the list and click Send.
When an MCP server asks you for input, the chat shows a card with its message and a form.
Send gives the values to the server, and Decline or Cancel gives none.
The chat offers an LSP plugin of `claude-plugins-official` under these conditions:

- The repo has files of its language.
- Its language server is on PATH.
- The plugin is not installed.

Install runs `claude plugin install` and loads the plugin into the chat.
Not now hides the offer in this view, and Never for this repo hides it in this browser.
A plugin install and a remote MCP server need their hosts in the egress list of the repo.
The MCP list works only in a container or a host repo that this build of jad started.
A host repo runs on through a restart of the daemon, with the guest of the build that started it.
If the status bar shows `older guest: restart the repo`, stop and start the repo.
The menu also sets the effort (Low, Medium, High, Extra high, or Max) and turns Ultracode on or off.
Ultracode runs multi-agent workflows on each task and uses many more tokens.
The model button chooses one of the models that Claude offers.
These settings are for one chat.
A new chat starts with the defaults of Claude.
The paperclip, a paste, or a drop on the chat attaches files: images (PNG, JPEG, GIF, WebP), PDF, and text.
A message takes at most 8 files and 512 KB of files in total.
The page scales a larger image down to JPEG.
Resume a past chat lists the past chats of Claude in the repo, newest first.
It is in the + menu, the command palette, and the clock button of the chat.
A click resumes one.
If a chat is open in a session, you cannot resume it a second time.
The click goes to its tab.
A resumed chat shows at most the last 192 KB of its old messages.
The page sends only these commands, and the guest writes the input of Claude from them, so a page cannot write raw input to Claude.
The audit log records each permission answer (`chat.perm`, with the number of answers to questions), each change of the mode, model, effort, and Ultracode (`chat.mode`, `chat.model`, `chat.effort`, `chat.ultracode`), and each resume (`chat.resume`).
It also records each change of an MCP server (`chat.mcp`, with the op and the name), each answer to an MCP server (`chat.elicit`, with the action), and each plugin install (`chat.plugin`).
It never gets a URL, a header, an environment value, or a value of an answer.
For a message with files, `chat.send` records the count, the size, and the media types.
The audit log never gets the text of a message or the name or content of a file.
The agent map lists each agent that Claude starts in the chat.
For each agent, it shows:

- The state, the description, and the type.
- If the agent runs in the background.
- The model that it asked for and the model that answers.
- The tokens, the tool uses, and the time.
- The summary.

It opens by itself while an agent runs, and then lists only the running agents.
An agent goes away from this list when it ends, and the map closes when no agent runs.
Show all lists all agents of the chat, and Running only goes back.
The × hides the map until the next agent starts.
The agents button opens the map with all agents, and a second click hides it.
The messages of an agent stay out of the chat: the chat shows only its tool card.
The cache indicator shows how long the prompt cache of the chat stays warm.
The time is 5 minutes or 1 hour after the last request, as Claude wrote the cache.
A message to a cold cache writes the whole conversation to the cache again, and that costs more.
Slash commands of the terminal UI do not work in a chat.
The 512 KiB buffer holds the recent part of a chat: after a reload, a long chat shows only its end.
A switch to another repo or tab keeps each terminal and its scrollback in the page.

In a terminal, these actions copy text and open links:

- Ctrl+Shift+C, or Cmd+C on macOS, copies the selected text.
- A program with mouse mode, as the terminal UI of Claude, gets each click. Hold Shift, or Option on macOS, to select text anyway.
- A copy of a program, as `c to copy` of Claude, reaches the clipboard through OSC 52. The page takes it only within 2 seconds after a key press in that terminal, and it never lets a program read the clipboard.
- A click on a link of a program opens an `http` or `https` URL in a new tab. The desktop app opens it in the default browser.
The buttons Start, Stop, and Remove are on the row of each repo in the repo list.
They show on the selected row, on a row under the mouse pointer, and on keyboard focus.
Stop asks for a confirmation, because each session in the container ends.

Add repo opens a folder dialog below the home directory.
It shows only directories and marks each git repo and each repo that jad knows.
It follows a symlink only to a directory below the home directory.
Type into the field at the top to filter the folder.
With two or more characters, the dialog also finds folders anywhere below the home directory, and the git repos first.
The search reads the folder tree to depth 6, at most 20000 folders or 2 seconds, and keeps it for 30 seconds.
It skips hidden folders unless Show hidden is on, and also `node_modules`, `__pycache__`, `site-packages`, `venv`, `~/go/pkg`, and the `target` folder of a Cargo project.
A text that starts with `~` or `/` is a path: the dialog shows its folder as you type.
The keys of the field:

- The arrow keys select a folder, and Enter opens it.
- Ctrl+Enter adds the selected folder.
- Tab completes the path of the selected folder.
- Backspace in the empty field goes to the parent folder, and Escape clears the field.

Remove is possible for a stopped repo and asks for a confirmation.
An option of that dialog also removes the home volume and the scratch directory.

The Workspace view is the default.
It shows the files and the editor at the left and the agent sessions of the repo at the right.
The + button of the agent panel starts a Claude, Codex, or shell session.
A Claude or chat tab shows the title of its conversation: the title of `/rename`, else the title that Claude Code generates.
Without a title, the tab shows the kind and a number, as Claude chat 2.
A double-click on a session tab, or Rename in its context menu, renames it.
A middle click on a session tab, or Close in its context menu, closes the tab.
For Close, the workbench asks first if the session still runs.
For a middle click, it asks first only if Claude Code is active.
Claude Code is active when a chat works or waits for you, or when a Claude terminal UI runs.
The session then gets SIGHUP, and SIGKILL after 5 seconds.
The dot of a tab shows the state of the session:

- Amber and pulsing: a chat works.
- An amber ring: a chat waits for an answer or a permission.
- Green: a chat is ready.
- Grey: the guest is disconnected or the session ended.
- Red: the session failed.

The tab of a Claude session also takes the color that `/color` sets in it.
A white dot marks a session in the background with new output.
A terminal session shows no activity state, because the daemon does not report one.
Compact tabs, in the + menu, the context menu, or the command palette, shows each tab as its icon and its state dot.
If the tabs do not fit, the < and > buttons at the two ends of the tab bar scroll the tabs. The mouse wheel also scrolls them.
The panel can split into two sessions and open a session in a new window.
The layout buttons set a balanced layout, an agent focus, or an editor focus, and each has a tooltip.
The button of the layout in use is marked.
The maximize button of the agent panel fills the work area with it, and a second click restores the layout.
The sessions keep running during a maximize.
Each repo keeps these in the browser: the panel widths, the state of its explorer, and the maximized panel.
An editor without an open file shows Open file, Search the workspace, Review changes with the number of changed files, and Focus the agent.
Open file and Search the workspace show their shortcuts: Ctrl+P and Ctrl+Shift+F, with ⌘ on a Mac.

The host control drawer at the bottom shows the requests of all repos and the grants of one repo.
While a request waits, these are the grants of the repo of the oldest request, and else of the selected repo.
A new request opens the drawer without a move of the keyboard focus, and the button at the top right opens and closes it.
A request shows its repo, its target, and the seconds until the refusal.
Allow takes a lifetime for the new rule, and Revoke ends a grant. The repo list also marks the repo.
The grants with no end show as one row with their count, and Show lists them.
The Network view of a repo shows its rules with their end and their open connections.
It can allow a target, extend a rule, and revoke a rule, which closes its open connections.
It also shows the last connections, allowed and refused, with the refusal reason.

The Editor view of a running repo shows its files in a tree and opens a text file in a tab.
The editor loads on its first use and colors the syntax of most languages.
Ctrl-S saves the file, and F1 lists the commands of the editor.
In the Editor and Workspace views, Ctrl-P opens a file by name, and Ctrl-Shift-F searches the text of the files with ripgrep.
Both leave out the files that `.gitignore` names, and `.git`.
The search shows the first 1000 matches and opens the file at the line of a match.
In a terminal, these keys go to the shell.
Ctrl-Shift-P and the search field at the top list the commands of the page in each view.
If a process changes an open file, a tab without changes loads the new text, and Undo brings the old text back.
A tab with changes shows "changed on disk" instead.
Its next save asks if you want to load the file from disk or overwrite it.
The tabs keep their text across a switch of the view or the repo, and close when the container stops.
A middle click on an editor tab closes it, as its × does.

The tree shows the directories first, and in each group the names from A to Z, as a file manager does.
Names compare numbers as numbers, so `PHASE-30.md` comes before `PHASE-128.md`.
A click on the sort button above the tree turns the order around: Z to A, or newest first.
Hold the sort button, or right-click it, to open the menu of the sort orders:

- By name, A to Z
- By name, Z to A
- Oldest first
- Newest first
The browser keeps the sort order for all repos.

In a git repo, the tree marks each changed file with a code.
The codes are M changed, A added, D removed, R renamed, U in conflict, and ? not tracked.
A directory with a changed file below it shows a dot.
Changes lists only the changed files, with the branch.
A click on a changed file shows it against HEAD side by side, and Diff and Edit switch the open tab between the two views.
The right side of the diff is the tab itself, so an edit there changes the file, and Ctrl-S saves it.
The marks follow each change of a file and each switch to the Editor view.
So a commit in a terminal shows when you come back.

A secret request shows in the same place, and the rail marks its repo.
Allow is possible only for a secret that is in the store.
The Secrets view of a repo shows its grants, with extend and revoke, and grants a secret for a lifetime.
It sets or removes the login of `claude` and `codex` for the repo.
It also lists the store, adds a secret, and changes a value.
The value field forgets the value after each save, and the page never shows a value.
Remove of a secret asks for a confirmation and names the repos with a grant or a login for it.

The Folders view of a repo shows its folder grants, with extend and revoke.
Choose a folder opens the folder dialog, and the grant takes the access and the lifetime of the view.
The dialog shows the reason of a refusal.
The status bar shows the version of the daemon, as `jad v0.3.4`.
After an upgrade, `New version of jad: Reload` loads the client of that version.
The Ports view of a repo lists the ports that listen in its container, and starts and stops their forwards.
The Settings view has two parts.
Your settings apply to all repos, and the browser keeps them.
They are the names of the view tabs, Claude as a chat, and what the + button starts.
The settings of the repo follow, for example its git mode.

### Desktop app

The desktop app shows the workbench in a window of its own, without a browser (ADR-018).
`install.sh` installs it on Linux and macOS, but not in WSL2.
On Linux, it goes to `~/.local/share/jad/desktop`.
On macOS, it goes to `~/Applications/jad.app`.
To install no app, set `JAD_DESKTOP=0` for `install.sh`.

If the app is installed, `jad open` starts it, unless you give `--print`, `--tab`, or `--browser`.
The app runs `jad open --json` to get a one-time link and the local CA.
It accepts a certificate of `127.0.0.1` or `localhost` only if the local CA of jad signed it.
So the app needs no trust in the system store.
It opens a link to a different site in the default browser.
The app loads the pages from the daemon, so an update of jad changes the workbench without a new app.
When the session ends, the app gets a new one-time link itself, so the login page does not stay.
If that fails, click **Log in again with the jad app** on the login page, or run `jad open`.

### App window

`jad install` also writes a menu entry, `jad.desktop`, with the logo as its icon.
The entry runs `jad open`.
If a Chromium-based browser is installed, `open` shows the workbench in a window of its own, with no tabs and no address bar.
The title bar of that window shows the icon and the name, so the workbench header does not show them.
`open` tries Chromium, Google Chrome, Brave, Microsoft Edge, and Vivaldi, in that order.
`--browser` names another browser, and `--tab` uses the default browser through `xdg-open`.
Firefox has no app window on Linux, so with Firefox only, `open` opens a tab.

The workbench is also a progressive web app (PWA, a web page that a browser can install as an app).
To install it in a Chromium-based browser, click the install icon in the address bar.
The browser must trust the local CA, or it refuses the service worker and the install.
The installed app opens at the password login, because only `jad open` gives a one-time link.
In the installed app, the workbench header is the title bar of the window: drag the header to move the window. To get the title bar of the browser back, use the menu of the app.
The service worker keeps the page, the icons, and the files under `/assets/` in the browser cache.
It never caches the API, the sockets, or the login.
After an update of jad, the page loads the new files, and the worker removes the old cache.

### Language servers

The editor gets diagnostics, hover, completion, and go to definition from a language server in the container:

| Language of the file | Server |
|---|---|
| Go | `gopls` |
| TypeScript, JavaScript | `typescript-language-server` |
| Python | `pyright-langserver` |
| Rust | `rust-analyzer`, if the image has it |
| C, C++ | `clangd`, if the image has it |

The page starts one server for each repo and language at the first open file of that language.
The guest starts the server in `/work` with no shell, and the daemon passes its messages through the WebSocket `/ws/lsp`.
No message of a server reaches the host otherwise.
The server ends when the page closes, the container stops, or the daemon restarts.
The audit log records each start.

The page treats the server as untrusted.
Hover text renders as Markdown, with no HTML and no command links.
The page refuses each change of files that a server asks for, so a server changes no file.
Go to definition opens only files of the repo.
A message of more than 512 KiB does not pass.

### Previews

The daemon serves previews of Markdown files and images on a second origin: the port after the port of the web interface.
A page of a repo never shows in the origin of the web interface, because a script there could use your session.

- Preview in the tab bar of a Markdown file shows the rendered file beside the text.
- A click on an image file in the tree shows the image there.
- The preview loads again after each save and each change of the file on disk.

The page asks the daemon for a token for the repo, which ends after one hour or at the stop of the container.
A preview URL is `https://127.0.0.1:7434/TOKEN/PATH`, and the token is the only access control of that origin.
The guest reads the file, so the path rules of the editor apply, and an image can have up to 512 KiB.
The Markdown renderer drops raw HTML and links with a `javascript:` URL.
Each answer has a CSP with `sandbox` and `default-src 'none'`.
So the page runs no script, has no origin of its own, and loads images only from the preview origin.
The CSP `frame-src` of the web interface permits only the preview origin, so a link in a preview cannot load another site into the frame.
The plan preview of the chat uses a token of its own that shows only the plan text, with the same CSP.
The daemon keeps at most 16 such texts of up to 256 KiB each, and each ends after one hour.

### Port forwards

A port forward gives a TCP port of a container on `127.0.0.1` of the host, as for a dev server on `127.0.0.1:18080` in the container (ADR-023).
The container has no network, so the forward goes through the guest and the socket `fwd.sock` of the daemon.

The guest reads the listening ports of the container every 2 seconds.
The Ports view of a repo lists them, with the process and the listen addresses.
Forward on a row starts a forward, and Stop ends it.
The field under the list forwards a port that the list does not show.
`jad port ls`, `jad port add`, and `jad port rm` do the same from the command line.
No port gets a forward by itself.

The daemon listens on the same port number of the host, or on a free port if that port is in use.
`--host-port` sets the port of the host.
A forward ends when you stop it, when the container stops, or when the daemon stops.
The audit log records each start and end of a forward.

On the gateway, a forward is also on the forward origin, port 7435.
Open in the Ports view opens `https://HOST:7435/_jad/open/REPO/PORT`, after the login on port 7433.
That path selects the forward, and the origin then serves it from `/`, so the paths of the dev server work.
The origin shows one forward at a time in a browser.
To show another forward, open it again from the Ports view.
The gateway removes its session cookie from each request to the dev server, and sends the `Host` `localhost:PORT`.

A host repo has no forwards, because its processes listen on the host.

### Test containers

A test container is a second container of a repo, for a test deployment (ADR-024).
It runs the image of the repo with sshd, and only its repo reaches it.
Start one with the flask button of a running repo in the repo list, in the Settings view of the repo, or with `jad test start`.
Its name is the name of the repo with `-test`, as `proj-test`, and a second one gets `proj-test2`.

In the repo container, these commands reach it:

- `ssh proj-test` logs in as the user `jad`. The daemon writes the key and the host key into `~/.ssh/jad` of the repo, so ssh checks the host key.
- `curl http://proj-test:8080/` reaches a linked port. Give the ports with `--port`, or in the Ports field of the Settings view. A port that is not linked is refused.

The egress proxy of the repo routes the name, before the egress rules.
No other repo reaches the test container, and it reaches no repo.
sshd runs as the user on port 2222 of the test container, as a session that shows its log.
The test container has no agent login, no host skills, and an empty `/work`.
It reaches the network only through its own egress rules.

With the podman mode, podman 5 runs nested containers in the test container (ADR-026).
Turn it on at the start, with Podman inside in the Settings view or `jad test start --podman`.
The mode gives the test container these rights, in its user namespace only:

- The capabilities `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID`, and `SYS_CHROOT`. It gets no `SYS_ADMIN` and keeps `no-new-privileges`.
- The device `/dev/fuse`.

The agent of the repo uses these rights through ssh, so the mode opens more kernel code to it.
The rights give nothing on the host.
A pull goes through the egress proxy and needs a rule of the test container for the registry, as `jad egress allow proj-test quay.io`.
A nested container shares the network, the host name, and `/proc` of the test container.
So a server in a nested container on a linked port is at `http://proj-test:PORT/` for the repo.
A repo container and a test container without the mode have no capabilities, and podman fails in them.

A test container always has an end: `15m`, `1h` (the default), `4h`, or `8h`.
Extend gives it a new end, counted from now.
At the end, the daemon stops it, removes it with its home volume and its files, and empties the ssh files in the repo.
A removed repo ends its test containers.
The audit log records each start, extend, and end.

The repo container needs the image of this version, because the image includes `/home/jad/.ssh/jad/*.conf` in the ssh configuration.
After an upgrade, run `jad image build`, then stop and start the repo.

### Customize the image

`jad image build` builds the base `localhost/jad-base:latest` from the recipe in the binary.
The base is Debian 13 (trixie) with Node.js 22.
If `~/.config/jad/image/Containerfile` exists, it then builds that file on top of the base as `localhost/jad:latest`.
The build context is that directory, with `--build-arg BASE=localhost/jad-base:latest`.
Without the file, the base gets the name `localhost/jad:latest` too.

The base has Playwright with the headless shell of Chromium, for browser tests of a dev server in the container.
`playwright test` and `chromium.launch()` work without a download, and need no network for a page on `127.0.0.1`.
The browsers are in `/opt/playwright`, which `PLAYWRIGHT_BROWSERS_PATH` names.
A project that pins another version of Playwright runs `npx playwright install --only-shell chromium` one time, with egress rules for the download hosts of Playwright.
That browser stays in the container until the container stops.

`jad image init` writes an example overlay.
The build refuses an overlay whose last stage does not come `FROM ${BASE}`, or that ends with a `USER` other than `jad`.
So the guest, the user, and the hardening of the base stay.
The run options of the container are the same for each image (ADR-007).
An earlier stage can come from another image, for a binary to copy.

An upgrade with a new recipe builds the base again, and the overlay on top of it.
`jad install` and `jad doctor` compare the labels `io.jad.recipe` and `io.jad.overlay` of the image with the binary and the overlay directory.
The directory is below `~/.config/jad`, so no folder grant reaches it, and an agent cannot change the next image.

### Housekeeping

`jad janitor` and the Housekeeping view show the processes of jad and the space that caches and leftovers use (ADR-017).
The report has two parts:

- Running: the daemon, its egress proxy, the containers of jad and aditor, and the processes of jad of other daemons.
- Space: one row for each item, with its ID, its size, and a safe flag.

The janitor finds these items:

- Tool caches in each home volume: the Go build and module caches, the Cargo registry, and the npm and pip caches.
- Old Claude data in each home volume: transcripts, shell snapshots, todo lists, debug logs, and file history. Data is old after 30 days by default.
- Images without a name, from older builds of the image, and images of aditor.
- Stopped containers, home volumes, and state directories of removed repos.
- Guest binaries of older builds that no process runs.
- Home volumes of aditor.
- Rust `target` directories and `node_modules` directories in the repo directories, to a depth of 3.

`jad janitor clean --safe` removes each safe item.
A home volume, a build output, and an image without a name from a different tool are not safe.
Such an item goes only if you give its ID.
An item stays if a container that runs uses it, or if it is in the home volume of a repo whose container runs.
The janitor reports the Claude data and the build outputs of a host repo, and never removes them.
It removes nothing by itself, and it does not stop a process.
Each removal goes to the audit log.
`jad doctor` warns when a safe clean frees 5 GiB or more.

### Stop and start

`stop` stops and removes the container.
The home volume and the scratch directory keep their content for the next `start`.

The next `start` resumes the agent sessions that ran at the stop: each Claude chat, each Claude terminal UI with `claude --resume`, and each Codex session with `codex resume`.
Each one continues its conversation.
A shell starts empty.
The daemon keeps the list in `~/.local/state/jad/repos/ID/reopen.json` and updates it at each change of the sessions.
So the sessions also come back after a crash of the container or of the host.
The list holds only the kind and the id of each conversation.
A session gets its id some seconds after its start, so a session that was younger at the stop does not come back.

### Host repos

A host repo runs directly on the host, without a container (ADR-014).
Use it for a repo that needs the tools, the files, the network, or the agent logins of the host.
Add one with `jad add --host DIR`, or with "Run on the host, without a container" in the Add a repo dialog.
The choice stays: to change it, remove the repo and add it again.

`start` runs the guest as the systemd user unit `jad-host-ID`.
The terminals, the editor, the chat, git, search, the language servers, `creds`, and `request` work as in a container.
Each session starts in the repo directory, with your real home directory and the `PATH` of your login shell.
The guest reads that `PATH` from an interactive login shell, so a `PATH` line in `~/.zshrc` or `~/.bashrc` counts.
It also adds `~/.local/bin`, `/usr/local/bin`, and on macOS `/opt/homebrew/bin`, if they exist.
A shell session runs your login shell, for example zsh on macOS.
The agents use your own logins and settings on the host.
jad gives a host repo no stored login and writes no file into your home directory.
`stop` stops the unit and all processes of the repo.

A host repo has no sandbox.
An agent, a build, a git hook, or a language server in it runs as your user, with all your files and your network.
Network rules, folder grants, the git mode, the host skills mount, and the home volume do not apply.
`jad add --host` prints a warning about this.
`jad ls` shows `host` or `container` as the runtime of each repo.
The workbench marks the repo with `host` in the repo list and "Host · no sandbox" in its bar.
A repo in a container has the mark "Container" in its bar.

### Network gateway

The network gateway lets each user of a Linux host log in to their own daemon from the network (ADR-019).
The user logs in with a user name and a password.
It has three parts:

- `jad-gateway.service` runs `jad gateway` as the system user `jad-gateway`. It listens on `0.0.0.0:7433` for the workbench, on the next port for the previews, and on port 7435 for the port forwards.
- `jad-login.socket` starts `jad login-helper` as root, with no network. Only the gateway can connect to its socket `/run/jad-login.sock`. The helper checks the password through PAM, with the service `jad`, and starts the daemon of the user.
- The daemon of each user in the group `jad-users` connects to the gateway through the socket `/run/jad/link.sock`. The gateway gets the user ID of each link from the kernel. The daemon then listens on no TCP port.

On Linux, `install.sh` asks one time if it must install the gateway, and it runs `jad gateway install` with `sudo`.
If you answer no, it does not ask again: it writes `~/.config/jad/no-gateway`.
If the gateway is installed, each run of `install.sh` updates it, so the gateway and the daemons have the same version.
Set `JAD_GATEWAY=1` or `JAD_GATEWAY=0` to answer without the question.
Without a terminal, as in a script, `install.sh` does not install the gateway.

To install the gateway by hand, run `sudo jad gateway install`.
It adds the group `jad-users` and the system user `jad-gateway`, copies `jad` to `/usr/local/bin/jad` unless it runs from the Debian package, and writes `/etc/jad/gateway.json`, `/etc/pam.d/jad`, and the system units.
It adds the user that runs `sudo` to `jad-users`, and restarts the daemon of that user in the gateway mode.
Then do these steps:

1. Add each other user to the group: `sudo usermod -aG jad-users USER`.
2. Each other user runs `jad install --now`, or restarts the daemon with `systemctl --user restart jad`.
3. Open `https://HOST:7433` and log in with a user name and its password.

The gateway applies these rules to each login:

- The login helper refuses `root` and each user outside `jad-users`.
- After 5 failed logins from one address or for one user, the helper refuses each login from that address or for that user. The first block is 30 seconds. Each more failure doubles that time, up to 15 minutes.
- Each failure waits 2 seconds. The answer does not tell if the user exists.
- At most 32 logins run at a time.
- A session belongs to one user, and the gateway sends its requests only to the daemon of that user. A logout closes the terminals and the event socket of that session.
- If the daemon of the user does not run, the helper starts the user manager and `jad.service` of that user.

`jad open` gets its one-time link from the gateway, through the link of the daemon.
The desktop app uses that link.

The gateway signs its certificate with its own CA in `/var/lib/jad-gateway/tls`.
At its first start, the gateway makes the CA.
The CA can sign only for `localhost`, the loopback addresses, the hostname, the addresses of the host, and the `hosts` of the configuration.
To trust the CA in a browser, import `/var/lib/jad-gateway/ca.pem`.
If the host gets a new name or address, move `/var/lib/jad-gateway/tls` away, restart the gateway, and trust the new CA.
With `cert` and `key` in the configuration, the gateway uses that certificate, and sends `Strict-Transport-Security`.
To read a new certificate, run `systemctl reload jad-gateway`.

The gateway refuses a request with a `Host` that is not a name or an address of the host, or of `hosts`.
The previews of a user are at `https://HOST:7434/u/UID/`.
The port forwards of a user are on `https://HOST:7435/`, with the session of the login.
A firewall must let the three ports through.

### macOS

On macOS, jad runs host repos only (ADR-015).
On macOS, podman runs its containers in a Linux virtual machine (VM).
The sockets of the guest and their peer check do not cross the VM boundary.
So the daemon has no container runtime, and `jad add` without `--host` fails.

The differences from Linux:

- The installer puts `jad-darwin-amd64` or `jad-darwin-arm64` in `~/.local/bin` and runs `jad install --now`.
- `install` writes the LaunchAgent `~/Library/LaunchAgents/io.jad.daemon.plist` and starts it with `launchctl bootstrap`. There is no image and no linger.
- `install` writes the app `~/Applications/jad.app` with the icon of jad. Spotlight and Launchpad find it, and it runs `jad open`. If `install.sh` installed the desktop app there, `install` keeps it. `--desktop=false` does not write it.
- `install` trusts the local CA in the login keychain with `security add-trusted-cert`. macOS asks for your password. Safari, Chrome, Edge, and Brave use this trust.
<!-- ste-lint: disable-next-line synonym-rotation -->
- `start` runs the guest of a host repo as the launchd job `io.jad.host-ID`. Its property list and its log are in `~/.local/state/jad/launchd/`.
- The guest takes `PATH` and `SSH_AUTH_SOCK` from your login shell, with `~/.zshrc`. So ssh in each session uses the agent of your shell, such as Secretive with keys in the Secure Enclave, and its prompt shows. launchd alone gives the agent of macOS.
- `stop` ends the process group of the guest. A process that started a session of its own, such as a terminal session, stays until the guest ends it.
- The sockets are in `~/Library/Caches/jad/run`, or in `$XDG_RUNTIME_DIR/jad` if the variable is set.
- `open` uses the app window of Chrome, Chromium, Brave, Edge, or Vivaldi from `/Applications` or `~/Applications`. Without one, `open` gives the page to open(1).
- The macOS build has no PAM, so the login page shows no password field. Log in with `jad open`, or with the desktop app.
- The daemon log is `~/Library/Logs/jad/daemon.log`.

### WSL2

The Linux build runs in WSL2 on Windows, with containers and host repos.
WSL1 cannot run rootless podman, so jad does not run there.
The distribution must start systemd: `/etc/wsl.conf` must have `systemd=true` in the section `[boot]`.
If systemd does not run, `install.sh` stops and tells you the change, and `jad doctor` shows the check `wsl systemd` as failed.

The differences from Linux:

- `install` also trusts the local CA in the Windows root store of the user, with `certutil.exe -user -addstore Root`. Windows asks you to accept the certificate. Edge and Chrome on Windows use this trust.
- `open` gives the page to `wslview`, if it is on PATH, or else to `explorer.exe`. The default browser of Windows opens the page through `\\wsl.localhost`. `--tab` has no effect, and `--browser` names a browser in WSL.
- WSL forwards `127.0.0.1:7433` to Windows, so the Windows browser reaches the web interface.
- Linger has no effect when WSL stops the distribution. WSL stops it some seconds after the last Windows process of the distribution ends, and the containers stop with it.

### Tests of the threat model

`make integration` runs a daemon in the test process with real rootless podman and the image `localhost/jad:latest`.
It starts a container for a new repo in a temporary directory and attacks each boundary from inside the container.
At the end, it removes the container, its volume, and the directory.
Without podman or the image, the tests skip.
The tests prove these claims:

- The container has no network interface except loopback, no DNS, and no direct connection out.
- A process in the container cannot write in `/run/jad` or replace a socket there.
- A connection to an unknown target waits for an answer, and a refusal holds.
- Loopback, an address of the host, and the port of the web interface stay refused, also with a `--private` rule.
- A rule lets a public host through, and its revoke closes an open tunnel. This test needs the internet and skips without it.
- `creds get` gives a secret only during a grant of the repo of the container.
- The value of a secret rests in no file and no environment of the container.
- The file API refuses `..`, an absolute path, a symlink out of `/work`, and a write in `.git`.
- In the `guarded` git mode, `.git/hooks` and `.git/config` are read-only, and git works.
- A second process on `ctl.sock` is refused and recorded, and the guest stays connected.
- A read-only folder grant cannot be changed, and its revoke removes the folder.
- A grant of another repo is read-only and has an end. The daemon refuses a writable or a permanent one.
- A port of the container reaches the host only through a forward of the user, and a process in the container cannot use `fwd.sock`.
- Only the repo reaches its test container: with ssh and the linked ports. A port that is not linked is refused, and ssh fails after the end.
- podman fails in the repo container. In a test container with the podman mode, it runs a nested container through ssh without `SYS_ADMIN`, and a nested server answers on a linked port.

## Options

`--listen` *addr*
: With `daemon`, the address and port of the web interface. It must be a loopback address. The default is `127.0.0.1:7433`. The previews use the next port, `7434` by default.

`--pam-service` *name*
: With `daemon` or `login-helper`, the PAM service of the password login. The default is `jad`. If `/etc/pam.d/jad` does not exist and `/etc/pam.d/aditor` exists, the default is `aditor`.

`--config` *file*
: With `gateway`, the configuration file. The default is `/etc/jad/gateway.json`.

`--print`
: With `open`, print the link and start no browser. Without a graphical session or a browser, `open` prints the link.

`--tab`
: With `open`, open the link in a tab of the default browser through `xdg-open`, not in an app window.

`--browser` *name*
: With `open`, the Chromium-based browser for the app window, as a command name or a path.

`--now`
: With `install`, also enable the unit and start or restart it, so a running daemon uses the new binary.

`--desktop`
: With `install`, also write the menu entry and the icon, or `jad.app` on macOS. The default is true. `--desktop=false` writes only the unit.

`--linger`
: With `install`, turn on linger through `loginctl enable-linger` if it is off. The default is true.

`--trust`
: With `install`, put the local CA into the trust stores of Chromium and Firefox, with `certutil`. The default is true. `--trust=false` leaves the stores as they are.

`--image` *mode*
: With `install`, build the image: `auto` when it is missing or has the recipe of another version or an older overlay, `always`, or `never`. The default is `auto`.

`--host`
: With `add`, run the repo on the host, without a container and without a sandbox (ADR-014).

`--no-cache`
: With `image build`, build all layers again.

`--tag` *ref*
: With `image build`, the final image reference. The default is `localhost/jad:latest`. The base is always `localhost/jad-base:latest`.

`--all` (since v0.3.9)
: With `egress ls`, `egress allow`, `egress revoke`, and `egress extend`, the rules for all repos, in place of the repo. With `egress answer`, allow the request with a rule for all repos.

`--for` *life*
: With `test start` and `test extend`, the lifetime of the test container: `15m`, `1h`, `4h`, or `8h`. The default is `1h`. With `egress allow`, `egress answer`, and `egress extend`, the lifetime of the rule. With `secret grant` and `secret extend`, the lifetime of the grant. The default is `15m`. With `folder grant` and `folder extend`, the lifetime of the folder grant. The default there is `1h`.

`--port` *n*
: With `test start`, a port of the test container that the repo reaches besides ssh. Repeat it for more ports, up to 16.

`--host-port` *n*
: With `port add`, the port on `127.0.0.1` of the host. Without it, the daemon takes the same port number as in the container, or a free port if that port is in use.

`--podman` (since v0.3.8)
: With `test start`, turn on the podman mode: podman runs nested containers in the test container, which gets 10 capabilities and `/dev/fuse` in its user namespace (ADR-026).

`--private`
: With `egress allow`, also let the rule reach private and link-local addresses, for a host in the LAN.

`--days` *n*
: With `janitor` and `janitor clean`, Claude data older than *n* days is old. The default is 30.

`--json`
: With `janitor`, print the report as JSON. With `open`, print the one-time link and the local CA as JSON, for the desktop app.

`--safe`
: With `janitor clean`, remove each safe item, and also the items with the given IDs.

`--yes`
: With `janitor clean`, remove without a question. Without a terminal, `janitor clean` needs it.

`--volumes`
: With `rm`, also remove the home volume and the scratch directory of the repo. The repo directory stays.

`--write`
: With `folder grant`, let the container change the folder. Without it, the folder is read-only. The daemon refuses `--write` for a directory of another repo.

## Exit status

0
: The command succeeded.

1
: The command failed, or `doctor` found a failed check.

2
: The command line is not correct.

## Environment

`XDG_RUNTIME_DIR`
: Necessary on Linux. The sockets go into `$XDG_RUNTIME_DIR/jad`. On macOS without it, the sockets go into `~/Library/Caches/jad/run`.

`JAD_GATEWAY`
: For `install.sh` on Linux: `1` installs or updates the network gateway with `sudo`, and `0` skips it. Without it, `install.sh` updates an installed gateway and asks one time on a new host.

`JAD_DESKTOP`
: For `install.sh`: `0` installs no desktop app.

`XDG_STATE_HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`
: The base of the state directory, of the unit directory, and of the menu entry. The defaults are `~/.local/state`, `~/.config`, and `~/.local/share`.

## Files

`~/.local/state/jad/repos.json`
: The registered repos, mode 0600.

`~/.local/state/jad/logins.json`
: The logins of the agents for all repos: the names of their secrets, no value. Mode 0600.

`~/.local/state/jad/audit.jsonl`
: The audit log, one JSON object for each line.

`~/.local/state/jad/egress.json`
: The egress rules of the repos, mode 0600.

`~/.config/jad/egress-default.txt`
: The default egress rules for all repos. The daemon makes it at its first start and reads it at each start.

`~/.config/jad/secret.key`
: The key of the secret store, 32 bytes, mode 0600. Without it, the secrets cannot be decrypted. The daemon refuses a key that other users can read.

`~/.config/jad/secrets.json`
: The encrypted secrets, mode 0600.

`~/.local/state/jad/secret-grants.json`
: The grants of secrets to repos, mode 0600.

`~/.local/state/jad/folder-grants.json`
: The folder grants of the repos, mode 0600.

`~/.local/state/jad/repos/ID/folders/`
: The mount points of the folder grants of one repo. Only the mount namespace of podman has the mounts.

`~/.local/state/jad/guest/`
: The guest binaries, one file for each build.

`$XDG_RUNTIME_DIR/jad/daemon.sock`
: The control socket, mode 0600.

`$XDG_RUNTIME_DIR/jad/i/ID/ctl.sock`, `$XDG_RUNTIME_DIR/jad/i/ID/egress.sock`, `$XDG_RUNTIME_DIR/jad/i/ID/req.sock`
: The socket of the guest, the proxy socket, and the socket for secrets and requests of one repo.

`~/.config/jad/tls/ca.pem`, `~/.config/jad/tls/ca-key.pem`
: The local CA of the web interface. The key has mode 0600.

`~/.config/jad/image/`
: The local overlay of the image: a `Containerfile` and its build context. Optional.

`/etc/jad/gateway.json`
: The configuration of the network gateway. If it exists, each daemon on the host uses the gateway and listens on no TCP port. The keys are `listen` (`0.0.0.0:7433` by default), `cert` and `key` (PEM files that `jad-gateway` can read), and `hosts` (more names and addresses of the host).

`/var/lib/jad-gateway/tls/`, `/var/lib/jad-gateway/ca.pem`
: The CA of the gateway, and a copy of its certificate that each user can read.

`/run/jad/link.sock`, `/run/jad-login.sock`
: The link socket of the gateway, and the socket of the login helper.

`/etc/systemd/system/jad-gateway.service`, `/etc/systemd/system/jad-login.socket`, `/etc/systemd/system/jad-login.service`
: The system units that `gateway install` writes.

`/etc/pam.d/jad`
: The PAM service of the password login. Without it, PAM uses `/etc/pam.d/other`.

`$XDG_RUNTIME_DIR/jad/open.html`
: The page that `open` gives the browser. It holds the one-time link, so the link is not in the argument list of the browser.

`~/.config/systemd/user/jad.service`
: The unit that `install` writes.

`~/.local/share/applications/jad.desktop`, `~/.local/share/icons/hicolor/scalable/apps/jad.svg`
: The menu entry and the icon that `install` writes.

`~/Library/LaunchAgents/io.jad.daemon.plist`
: The LaunchAgent that `install` writes on macOS.

`~/.local/state/jad/launchd/`
: On macOS, the property list and the log of the launchd job of each host repo.

## Examples

Install the latest release, and start a shell session in a repo:

```console
$ curl -fsSL https://github.com/scuq/jad/releases/latest/download/install.sh | sh
$ jad add ~/src/example
0123456789ab /home/alice/src/example
$ jad start ~/src/example
0123456789ab example running
$ jad session ~/src/example shell
session 1 (shell) started
```

Install jad from the apt repository on Debian or Ubuntu, amd64 or arm64 (ADR-020).
The repository is at `https://scuq.github.io/jad`, and each release updates it.
The signing key has the fingerprint `6FFA71EFF8CEB5C5D88147E9175AD59699150889`.
The package installs `/usr/bin/jad` and no desktop app.
Each user then runs `jad install --now`:

```console
$ sudo curl -fsSLo /usr/share/keyrings/jad.asc https://scuq.github.io/jad/jad.asc
$ printf '%s\n' 'Types: deb' 'URIs: https://scuq.github.io/jad' 'Suites: stable' \
    'Components: main' 'Signed-By: /usr/share/keyrings/jad.asc' |
    sudo tee /etc/apt/sources.list.d/jad.sources
$ sudo apt update && sudo apt install jad
$ jad install --now
```

Add the PostgreSQL client to the image of all repos:

```console
$ jad image init
$ sed -i 's/^# RUN /RUN /; s/^#   */    /' ~/.config/jad/image/Containerfile
$ jad image build
```

Store an API key from a file and let a repo read it for one hour:

```console
$ jad secret set example-key < ~/example-key.txt
$ jad secret grant --for 1h ~/src/example example-key
grant 0a1b2c3d4e5f: example-key until 2026-01-01 13:00:00
```

Give Claude Code in a repo its own token:

```console
$ claude setup-token
$ jad secret set example-claude
value of example-claude:
$ jad login set ~/src/example claude claude-token example-claude
$ jad session ~/src/example claude
session 2 (claude) started
```

`jad install` trusts the local CA. To do it yourself in Chromium and Firefox on Debian, for example for a new Firefox profile, then open the web interface:

```console
$ sudo apt install libnss3-tools
$ certutil -d sql:$HOME/.pki/nssdb -A -t C,, -n jad -i ~/.config/jad/tls/ca.pem
$ jad open
opened the workbench in the browser
```

For Firefox, import `ca.pem` in the certificate settings and select the trust for websites.

On a system where `/etc/pam.d/other` refuses all logins, install a PAM service for jad:

```console
$ printf 'auth required pam_unix.so\naccount required pam_unix.so\n' | sudo tee /etc/pam.d/jad
```

## Caveats

- The macOS desktop app has no notarization. If you download it in a browser, macOS says that the app is damaged. Install it with `install.sh`.
- The Linux desktop app needs unprivileged user namespaces for the Chromium sandbox. Ubuntu 24.04 and later block them for an app without an AppArmor profile, and the app does not start. Use `jad open --browser` there.
- The password login answers one password prompt only. A PAM stack that asks for a second factor cannot log in through the page. Use `jad open`.
- A repo directory must be below your home directory, and it cannot be the home directory.
- A host repo has no sandbox, and its processes have all the rights of your user. Add only a repo whose content and agents you trust with your files and network.
- A `.git` file of a worktree or a submodule gets no mount, so git does not work in that container.
- A program that ignores `HTTPS_PROXY` and `HTTP_PROXY` has no network.
- A restart of the daemon closes all open proxy connections. The rules stay.
- A process that read a secret can keep it after the grant ends. Revoke ends the next read, not the copies.
- A process with an open file or its working directory in a folder keeps that access after the grant ends. The daemon detaches the mount lazily.
- A port forward listens on `127.0.0.1` of the host without a login. Each process of the host can connect to it, also a process of another user. On a shared host, forward only a server that the other users can see.
- A restart of the daemon ends all port forwards. Start them again in the Ports view.
- The forwards of one browser on the forward origin of the gateway share its cookies.
- A preview link works for each program that has it, until its token ends. The page does not show the link, and it sends no referrer.
- A program that an overlay adds as root, with the setuid bit, does not gain privileges: each container runs with `no-new-privileges`.
- The servers for TypeScript and Python come with the image of this version. An older image has only `gopls`. Run `jad image build`, then stop and start the container.
- A read-only folder grant needs util-linux 2.39 or later on the host. With an older version, each read-only grant fails.
- A process with a writable grant of a directory can replace a subdirectory with a symlink. If it does so after the check of a grant of that subdirectory, the mount follows the symlink. Give a writable grant only for a directory whose subdirectories you do not grant later.
- A container keeps the guest of the jad version that started it. After an update, a new feature of the guest, such as `creds` or the search, fails with "unknown method" until you stop and start the container.
- A backup of `secrets.json` without `secret.key` cannot be decrypted.
- The connection log is in memory. A restart of the daemon clears it.
- Without linger, a logout stops the containers. `jad doctor` shows the setting.
- macOS has no container repos and no password login (ADR-015).
- Without linger, the end of the last session of a user stops the user manager and the daemon. This also applies after a login through the gateway. `jad install` turns linger on.
- The system units of the gateway run `/usr/bin/jad` of the Debian package, or else a copy in `/usr/local/bin/jad`. `install.sh` updates that copy. After another upgrade, run `sudo jad gateway install` again.
- In the gateway mode, a daemon has no web interface of its own. If the gateway does not run, `jad open` and the desktop app fail with "the daemon has no link to jad-gateway".
- With `/etc/jad/gateway.json`, a daemon that runs `daemon` without `--listen` listens on no TCP port. If the gateway does not run, use the workbench through the gateway only after it starts again.
- In WSL2, the containers stop when WSL stops the distribution. Keep a terminal of the distribution open while the agents work.
- On macOS, the launchd jobs run in the graphical login session. Without a login at the screen, as with SSH only, `start` of a host repo fails.

## See also

CHANGELOG.md, docs/architecture.md, docs/operator.md, docs/spikes.md, docs/threat-model.md, launchctl(1), pam(8), podman-run(1), security(1), systemd-run(1)
