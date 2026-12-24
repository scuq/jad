---
name: jad
description: How the jad container of this repo works, and what it permits. Load it before a download, a package install, a git push, ssh, or a secret. Load it also for a server, a browser test, a test deployment, sudo, podman, a file outside /work, and each of these that fails.
---

# jad container

## BLUF

You run in a rootless podman container of jad, one container for each repo.
The container has no network except through an egress proxy with rules that the user gives, no root, and no working podman.
Ask the user for a rule, a secret, a folder, a port forward, or a test container, with the exact name or port.

## Files

| Path | What | At the stop of the container |
|---|---|---|
| `/work` | The repo | Stays, it is on the host |
| `/home/jad` | Your home volume, one for each repo | Stays |
| `/scratch` | A directory for large temporary files | Stays |
| `/folders/NAME` | A host directory that the user granted, read-only unless the grant is writable | The grant can end at the stop or earlier |
| Other paths, such as `/tmp` and `/usr` | The image | Is lost |

- The host, its other repos, and its home directory are not in the container. The user can share a directory or another repo with a folder grant: it shows at `/folders/NAME`, at once and with no restart.
- Install a tool in your home directory, not in the system: `pip install --user`, `npm install -g` (the prefix is `~/.npm-global`), `go install`. Each install needs egress rules for its download hosts.
- A package of the system, such as one from apt, needs a change of the image. The user writes it in `~/.config/jad/image/Containerfile` on the host and runs `jad image build`.
- The `JAD_REPO` variable has the ID of the repo.

## Network

The container has loopback only, and no DNS.
Each connection goes through the proxy `127.0.0.1:3128`, which `HTTPS_PROXY` and `HTTP_PROXY` name.
A program that ignores these variables has no network.
ssh uses the proxy through `ProxyCommand jad-guest connect %h %p` in the image.

Each target must have a rule of the user:

- `example.com` is port 443. `example.com:22` is port 22. `.example.com` is the domain and its subdomains.
- If no rule covers a connection, the connection waits up to 30 seconds for the answer of the user. After a refusal or no answer, the connection fails.
- After a refusal, the proxy refuses the same target for one minute.
- A private address, such as `10.0.0.5`, needs a rule with `--private`.
- Loopback of the host and the addresses of the host are always refused. A rule cannot permit them.

If a connection fails, do not try again in a loop.
Tell the user the host and the port, and the command, for example `jad egress allow REPO example.com:443`.
The user can also allow it in the Network view, for this repo or for all repos.
The rules for the API and the login of Claude Code and Codex are on by default.

## Git

The git mode of the repo sets what you can change in `.git`:

- `guarded`, the default: you can commit. `.git/hooks` and `.git/config` are read-only, so `git config` without `--global`, `git remote add`, and a new hook fail. Use `git config --global` or `git -c KEY=VALUE`.
- `read-only`: you can read the history and cannot commit.
- `read-write`: you can change all of `.git`.

Only the user changes the mode, with `jad git-mode` or in the Settings view, and it applies at the next start of the container.
A push needs an egress rule for the git host, for example `github.com:22` or `github.com`, and credentials from a secret.

## Secrets

- `request secret NAME` asks the user for a grant of the secret NAME and waits up to 30 seconds for the answer.
- `creds get NAME` prints the value to stdout while a grant is in force. Without a grant, it exits with status 1.
- Do not write a value into a file of the repo, a log, or a command line that the user sees. Read it into a variable or a pipe.

## Servers and port forwards

A server in the container listens on `127.0.0.1` of the container, for example a dev server on port 18080.
jad lists each listening port in the Ports view of the repo.
The user starts a forward there, or with `jad port add REPO PORT`, and then opens it on the host.
No port gets a forward by itself, so tell the user the port.

## Browser tests

Playwright and the headless shell of Chromium are in the image, in `/opt/playwright`, which `PLAYWRIGHT_BROWSERS_PATH` names.
`playwright test` and `chromium.launch()` work with no download and no network for a page on `127.0.0.1`.
If the project pins another version of Playwright, run `npx playwright install --only-shell chromium` one time, with egress rules for its download hosts.

## Test containers

A test container is a second container of this repo for a test deployment, with sshd, that only this repo reaches.
Only the user starts one, in the Settings view of the repo or with `jad test start --port 8080 REPO`.
It has a time limit of 15 minutes to 8 hours, and at its end, jad removes it with all its files.

- `ls ~/.ssh/jad/*.conf` shows the names of the test containers, such as `proj-test`.
- `ssh proj-test` logs in as `jad`. `scp` works too. rsync is not in the image.
- `http://proj-test:8080/` reaches a port that the user linked. A port that is not linked is refused.
- The test container has an empty `/work`, no agent login, and its own egress rules.
- With the podman mode, podman 5 runs nested containers in the test container: `ssh proj-test podman run --rm IMAGE`. Only the user turns the mode on, at the start: `jad test start --podman REPO`, or Podman inside in the Settings view.
- A pull needs egress rules of the test container for the registry, such as `jad egress allow proj-test quay.io`. A nested container shares the network of the test container, so a linked port reaches a nested server that listens on it.

## Not possible

- sudo, root, and setuid programs: the container runs with no capabilities and `no-new-privileges`.
- podman and docker in this container: podman is in the image, but it fails here without capabilities. docker is not in the image. Use a test container with the podman mode.
- A connection to the host, or to a port of the host.
- A change of the skills in `~/.claude/skills` and `~/.agents/skills`: they are a read-only mount of the host.
- A change of the rules, grants, git mode, or image from inside the container. Only the user changes them.

## Sessions

The user can stop and start the container, for example after an update of jad.
At the next start, each Claude chat, each Claude terminal, and each Codex session resumes its conversation.
A shell starts empty, and processes such as servers do not start again.

## aibox

jad replaces aibox.
If the repo has a skill of aibox in `.claude/skills` or `.agents/skills`, jad turns it off for you at each start of the container.
The file in the repo stays.
If `CLAUDE.md`, `AGENTS.md`, or another text of the repo describes aibox, such as `.aibox.yaml`, its allowlist, or its squid proxy, follow this skill instead.
