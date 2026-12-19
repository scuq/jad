# Operator guide - install, run, and maintain jad

## BLUF

This guide gives the tasks of the user who runs jad on a workstation: install, daily approvals, updates, backup, and fault finding.
On Linux, jad needs rootless podman, systemd with linger, and a browser that trusts the local CA.
On WSL2, jad runs the Linux build, and systemd must run in the distribution.
On macOS, jad runs host repos only, through launchd.
Run `jad doctor` first, and fix each failed check.

## Install

The host needs rootless podman, systemd with user services, and glibc 2.31 or newer (Debian 11, Ubuntu 20.04, Fedora 32, or later), on amd64 or arm64.

1. Install the latest release: `curl -fsSL https://github.com/scuq/jad/releases/latest/download/install.sh | sh`.
   The script puts the binary in `~/.local/bin`, checks it against `SHA256SUMS`, and runs `jad install --now`.
<!-- ste-lint: disable-next-line synonym-rotation -->
   That writes the unit and the menu entry, turns on linger, builds the image, starts the daemon, and runs `jad doctor`.
   `JAD_VERSION=v0.1.0` installs a given release, and `PREFIX` another directory.
2. `jad install` trusts `~/.config/jad/tls/ca.pem` in Chromium and in each Firefox profile, if `certutil` is on PATH (`libnss3-tools`, `nss-tools`, or `nss`).
   Restart the browser. For another browser, trust `ca.pem` yourself, as the Examples of the README show.
3. Open the web interface: `jad open`.

### WSL2

WSL2 on Windows runs the Linux build, with the same host needs as Linux.

1. If `/etc/wsl.conf` does not turn on systemd, add these lines to it:

   ```ini
   [boot]
   systemd=true
   ```

   Then run `wsl.exe --shutdown` in Windows and open the distribution again.
2. Install podman and the latest release with the same `curl` command, in the distribution.
3. Accept the certificate when Windows asks: `jad install` trusts the local CA in the Windows root store of the user.
4. Open the web interface: `jad open`. The default browser of Windows opens it.

### macOS

macOS 12 or later, on amd64 or arm64, runs host repos only (ADR-015).

1. Install the latest release with the same `curl` command.
   The script puts `jad-darwin-ARCH` in `~/.local/bin` and runs `jad install --now`.
   That writes the LaunchAgent `io.jad.daemon`, trusts the local CA in the login keychain, starts the daemon, and runs `jad doctor`.
2. Type your password when macOS asks for it to trust the certificate.
3. Add a repo with `jad add --host DIR`.
4. Open the web interface: `jad open`. The password login does not work on macOS.

### From source

Build needs Go 1.27, gcc, the libpam headers (`libpam0g-dev` or `pam-devel`), and Node 22.

1. Build and install the binary: `make install`.
2. Set up the host: `jad install --now`.

## Release

Versions follow Semantic Versioning, and each release has a section in `CHANGELOG.md` (ADR-008).
Before 1.0.0, a minor version may break the command line, the state files, or the guest protocol, and a patch version never does.

1. Choose the version: a patch for fixes only, a minor for new features or, before 1.0.0, a break.
2. In `CHANGELOG.md`, move the entries of `[Unreleased]` into `## [X.Y.Z] - YYYY-MM-DD`, under Added, Changed, Deprecated, Removed, Fixed, and Security. Name each break.
3. Update the compare links at the end, and check the section: `.github/changelog.sh vX.Y.Z`.
4. Commit, tag, and push: `git tag -a vX.Y.Z -m vX.Y.Z && git push origin main vX.Y.Z`.

The tag starts `.github/workflows/release.yml`.
It refuses a tag that is not semver or has no section in `CHANGELOG.md`.

A mirror on GitLab runs `.gitlab-ci.yml`.
Each pipeline runs `make check` and builds the macOS binaries as job artifacts.
A `v*` tag also builds `jad-linux-amd64`.
The pipeline publishes no release.
It builds both binaries in Debian bullseye, checks that they link only libc and libpam and no glibc symbol newer than 2.31, and publishes them with `install.sh` and `SHA256SUMS` (ADR-007).
The section of the changelog becomes the release notes.
A tag such as `v0.2.0-rc.1` becomes a pre-release, which `releases/latest` and the installer skip.

`jad doctor` checks podman, a user that is not root, `XDG_RUNTIME_DIR`, linger, and the image.
Without linger, a logout stops the containers.

## Add a repo

The repo must be a directory below the home directory.

1. Select Add repo in the page, or run `jad add DIR`.
2. Select Start, or run `jad start REPO`.
3. Open a `claude`, `codex`, or `shell` session in the Terminals view, or run `jad session REPO KIND`.

A new repo gets the default egress rules of `~/.config/jad/egress-default.txt` and the `guarded` git mode.

## Daily tasks

### Approve a connection

An unknown target shows above each view for 30 seconds.
Select Allow and a lifetime, or Deny.
Allow a host and a port, not a domain suffix, when you can.
`jad egress requests` and `jad egress answer` do the same from a shell.

### Give a secret

1. Store the secret: `jad secret set NAME`, or Add in the Secrets view.
2. Grant it for a lifetime: `jad secret grant --for 15m REPO NAME`, or Grant in the Secrets view.
3. The agent reads it with `creds get NAME`.

An agent can also ask with `request secret NAME`, which shows like a connection request.
Give the shortest lifetime that the task needs, because a process that read a secret can keep it.

### Give the agents their login

One login for all repos:

1. Get a token: `claude setup-token` on the host.
2. Set it up: `jad login setup claude claude-token`, and paste the token.
3. For Codex, run `codex login` on the host, then `jad login import-codex`.
4. Start a new session. A session that runs keeps its old login.

An own login for one repo:

1. Store the token or the key: `jad secret set NAME`.
2. Set the login: `jad login set REPO claude claude-token NAME`.
3. Start a new `claude` session.

### Give a host folder

`jad folder grant --for 1h REPO DIR` shows DIR read-only at `/folders/NAME` in the container.
Add `--write` only when the agent must change the folder.
`jad folder revoke REPO GRANT` removes it at once.

### Change the mode of new chats

`jad chat-mode REPO MODE` sets `default`, `acceptEdits`, `plan`, or `auto`.
A new chat of the repo starts in that mode. The default is `auto`.

### Change the git mode

`jad git-mode REPO MODE` sets `read-only`, `guarded`, or `read-write`.
The mode applies at the next start of the container, so stop and start it.

## Update

1. Run the install script again, or `make install && jad install --now` from source.
   It builds the image again if the recipe changed, and restarts the daemon. The containers and their sessions continue.
2. Stop and start each container to get the new guest and the new image.

To add tools to the image, write `~/.config/jad/image/Containerfile` (`jad image init` gives an example) and run `jad image build`. The README section Customize the image gives the rules.

A container keeps the guest of the version that started it.
A new feature of the guest fails with "unknown method" until the container starts again.

### Update from aditor

aditor is the name of jad before ADR-012.
The install script installs `jad` and removes the `aditor` binary.
`jad install` stops and removes `aditor.service`, its menu entry, and its icon.
At its first start, the daemon does these steps:

1. It moves `~/.config/aditor` to `~/.config/jad` and `~/.local/state/aditor` to `~/.local/state/jad`, if the new directory does not exist.
2. It removes each container with the label `io.aditor.managed=true`.
3. It copies each home volume `aditor-home-ID` to `jad-home-ID`, if the new volume does not exist.

The local CA stays the same, so the browser keeps its trust.
The browser moves its `aditor.*` settings to `jad.*` at the first load, and you log in again.
Start each repo again: its container gets the new name.
The image links `/home/aditor` to `/home/jad`, so absolute paths in a copied home volume still work.

After a check of the repos, remove the old volumes and images:

```
$ podman volume ls --format '{{.Name}}' | grep '^aditor-home-' | xargs -r podman volume rm
$ podman image rm localhost/aditor:latest localhost/aditor-base:latest
```

The daemon keeps using `/etc/pam.d/aditor` until you rename it:

```
$ sudo mv /etc/pam.d/aditor /etc/pam.d/jad
```

## Backup

Copy these files, and keep the key apart from the store:

- `~/.config/jad/secret.key`, the key of the store.
- `~/.config/jad/secrets.json`, the encrypted secrets.
- `~/.local/state/jad/repos.json`, `egress.json`, `secret-grants.json`, and `folder-grants.json`.
- `~/.config/jad/egress-default.txt`, if you changed it.

The home volumes `jad-home-ID` hold the settings and the history of the agents.
`podman volume export` saves one volume to a tar file.

## Fault finding

| Symptom | Cause | Fix |
|---|---|---|
| The page does not load | The browser does not trust the CA, or the daemon does not run | Run `jad install`, or trust `ca.pem` yourself. Run `systemctl --user status jad` |
| "unknown method" in the page | The container runs an older guest | Stop and start the container |
| An agent has no network | No rule for the target, or the tool ignores `HTTPS_PROXY` | Look at the Network view. Allow the target |
| `creds get` fails | No grant, or the grant ended | Grant the secret again |
| A folder grant fails with "not read-only" | util-linux before 2.39 on the host | Update util-linux, or grant with `--write` |
| No language server in the editor | The image has no server for the language | Run `jad image build`, then stop and start the container |
| Containers stop at a logout | No linger | `loginctl enable-linger` |
| `jad install` fails at `systemctl --user` in WSL2 | systemd does not run in the distribution | Set `systemd=true` under `[boot]` in `/etc/wsl.conf`, then run `wsl.exe --shutdown` in Windows |
| The Windows browser shows a certificate warning | The Windows root store does not trust the CA | Run `jad install` again and accept the certificate |

The daemon writes its log to the journal: `journalctl --user -u jad`.
The audit log `~/.local/state/jad/audit.jsonl` has one JSON object for each action, with the actor, the action, the repo, and the details.
For example, this command lists the last 20 secret reads:

```console
$ jq -c 'select(.action == "secret.read")' ~/.local/state/jad/audit.jsonl | tail -n 20
```

## Remove

1. Stop each container: `jad stop REPO`.
2. Remove each repo with its volume and scratch directory: `jad rm --volumes REPO`.
3. Stop and disable the unit: `systemctl --user disable --now jad`.
4. Remove the image: `podman rmi localhost/jad:latest`.

jad never removes a repo directory.
