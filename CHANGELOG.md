# Changelog

All notable changes to jad are in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html) (ADR-008).
Before 1.0.0, a minor version may break the command line, the state files, or the guest protocol, and a patch version never does.

## [Unreleased]

## [0.3.16] - 2026-12-30

### Added

- In a chat, `/btw` and a question ask Claude a side question on a copy of the conversation, with no tools. The answer opens in a tab of its own and does not go into the chat.

### Changed

- The explorer sorts by name from A to Z by default, with numbers compared as numbers. A click on the sort button turns the order around. Hold the button, or right-click it, to select by name A to Z, by name Z to A, oldest first, or newest first.

### Fixed

- A message that you send while Claude works shows at once, dimmed, until Claude reads it. Before, it showed only after the turn, and a stuck turn hid it.
- If the session ends after 12 hours or after a restart of the daemon, the desktop app logs in again itself. Before, the app stayed at the login page on macOS, which has no password login.
- On a build without PAM, as on macOS, the login page shows no password field and tells you to run `jad open`.

## [0.3.15] - 2026-12-25

The build of v0.3.14 failed, so v0.3.14 has no release. This version contains its changes.

### Changed

- The explorer shows the oldest file first. The sort button above the tree switches between oldest first, newest first, and by name. By name, numbers compare as numbers.
- While the agent map opens by itself, it lists only the running agents, and an agent goes away when it ends. Show all lists all agents of the chat. The × hides the map until the next agent starts.

## [0.3.13] - 2026-12-25

### Fixed

- The pulsing agent and skill icons of the chat header have their full size and do not overlap the text.

## [0.3.12] - 2026-12-25

### Added

- If a slash command of Claude Code gives output, the chat shows it as a note. Output on stderr shows as an error note. After `/model`, the chat shows the new model.

### Changed

- While a turn runs, the chat header shows the skills of the turn and the running agents, each with a pulsing green icon. An agent goes away when it ends, and a skill goes away when the turn ends.
- The Skills button of the chat header shows the loaded skills of the available skills, for example 1/12. Its list shows all available skills, with the loaded skills first and in red.
- The colors follow one palette. Red marks the selection and the main action, green marks running, and gold marks host execution and caution. Two grays are for icons. Inactive icons have more contrast.
- The selected layout button is red. The explorer shows pixel icons for folders and files, and all files have the same icon.
- The dividers between the panels are 1 px lines. They still resize the panels, with a grab area of 7 px.
- Chat text has at most 100 characters per line. Code blocks and tool output use the full width.
- The title bar of the installed app is charcoal, the color of the header. A browser with a theme of its own can keep its color.
- The view tabs use the pixel icons of jad. The icon of the selected tab is red.
- The buttons of the explorer, the layout, the panes, the chat input, the past chats, and the log out use the pixel icons of jad. The tool rows of the chat use them for commands, searches, and other tools.
- The Settings view shows your settings for all repos first, then the settings of the repo. The status bar has no settings button.
- The view tabs show only their icons, and the name of a tab shows when the pointer is on it. To show the names, select Show the names of the view tabs in the Settings view.
- The editor, the tool rows, the Stop button of the chat, and the plugin offer use the pixel icons of jad. A running subagent shows its mark in green.
- A host repo shows the pixel host icon in its badge and in the host note. In the repo list, the icon replaces the word host, so the row has space for the session count. The badge has its own gold color, the same when the repo runs and when it is stopped.

## [0.3.11] - 2026-12-24

### Added

- The flask button of a running repo in the repo list starts a test container, with its ports, its end, and the podman mode.
- The header of the chat stays at the top while the output scrolls. Next to MCP, it shows the running agents and the loaded skills.

### Changed

- The start, stop, and share buttons of the repo list use the pixel icons of jad. The agent, skill, and MCP marks of the chat use them too. Start turns green and stop turns orange under the pointer, and a busy button turns yellow.

### Fixed

- On macOS, ssh in a claude or codex session of a host repo uses the ssh agent of the login shell, as Secretive. Before, it used the agent of macOS. Stop and start the repo to get it.

## [0.3.10] - 2026-12-24

### Added

- Rules for all repos (ADR-027): each repo uses such a rule, and it has an end and a revoke. Allow all repos on a request, For all repos on a rule, and `--all` of `jad egress` make one. The Network view groups the rules of the repo, the rules for all repos, and the default rules.

### Changed

- The host control drawer shows the grants with no end as one row with their count. Show lists them, so a new request no longer comes with a long list.
- While a request waits, the host control drawer shows the grants of the repo that asks, not of the selected repo.

## [0.3.8] - 2026-12-24

### Added

- Podman mode for test containers (ADR-026): with `jad test start --podman` or Podman inside in the Settings view, podman 5 runs nested containers in the test container. The test container gets 10 capabilities and `/dev/fuse` in its user namespace. A repo container gets neither.
- The skill `jad` (ADR-025) tells Claude Code and Codex in each container what they can do, and what they cannot do. It also names what they must ask the user for. The guest writes it at each start of the container, so stop and start a container to get it.
- At the start of a container, the guest turns off each aibox skill in `.claude/skills` and `.agents/skills` of the repo. It changes only the settings of the agents in the home volume. The files of the repo stay as they are.

### Changed

- The base image is Debian 13 (trixie), for podman 5.4. Run `jad image build`, then stop and start each container.

## [0.3.7] - 2026-12-23

### Added

- Test containers (ADR-024): `jad test start REPO`, or Start test container in the Settings view, starts `NAME-test` with sshd for a test deployment. Only the repo reaches it, with `ssh NAME-test` and the linked ports. It ends after `15m`, `1h`, `4h`, or `8h`. The image of this version is necessary in the repo container.

- A start of a container resumes the agent sessions that ran at its last stop: Claude chats, Claude terminal UIs, and Codex. Each one continues its conversation. So a restart for a new version of jad keeps them. The guest of this version must have started the container.

- The image has Playwright with the headless shell of Chromium in `/opt/playwright`, for browser tests in the container. The image is about 600 MB larger. `jad install` builds it again.

## [0.3.6] - 2026-12-23

### Added

- In a terminal, Ctrl+Shift+C, or Cmd+C on macOS, copies the selection. Option on macOS selects text in a program with mouse mode, as Shift does on Linux.
- `c to copy` of the terminal UI of Claude reaches the clipboard (OSC 52), within 2 seconds after a key press in that terminal.

### Fixed

- A click on a link in a terminal, as the sign-in URL of an MCP server, opened nothing in the desktop app. It now opens the default browser.

## [0.3.5] - 2026-12-22

### Added

- The status bar of the web interface shows the version of the daemon, as `jad v0.3.4`.

### Changed

- If GitHub gives no macOS runner, a release goes out without the desktop app for macOS. `install.sh` then installs no app, and the apt repository still gets the packages.
- The release v0.3.4 did not go out, because of that missing runner. This release holds its changes.

## [0.3.4] - 2026-12-22

### Added

- Port forwards (ADR-023): the Ports view of a repo lists the TCP ports that listen in its container. Forward gives such a port on `127.0.0.1` of the host. `jad port ls`, `jad port add`, and `jad port rm` do the same. On the gateway, a forward also opens on port 7435 after the login. A container that started before this version needs a restart.
- On Linux, `install.sh` asks one time if it must install the network gateway, and installs it with `sudo`. `JAD_GATEWAY=1` or `0` answers without the question. Each run updates an installed gateway.

### Changed

- `jad gateway install` adds the user that runs `sudo` to `jad-users` and restarts the daemon of that user in the gateway mode. So the gateway starts at the first install, also while that daemon used port 7433.

## [0.3.3] - 2026-12-22

### Added

- After an upgrade of jad, a window that stayed open shows "New version of jad: Reload" in the status bar. A click loads the new client. Before, the window kept the old client until a manual reload.

## [0.3.2] - 2026-12-22

Version 0.3.1 has a tag and no release: its build failed.

### Added

- A folder grant can show another registered repo in a container, read-only and with an end of `5m`, `15m`, `1h`, or `stop` (ADR-022). The Share button of a repo row makes these grants, in one or both directions.
- The repo list has a filter for the name, the path, and the state of a repo. A repo that waits for your answer stays in the list.
- Debian packages for amd64 and arm64 in a signed apt repository at `https://scuq.github.io/jad` (ADR-020). Each release updates the repository.

### Changed

- In the chat, the copy button of a terminal session copies only the commands, with no prompt and no output. A session is a `console` block, or a shell block whose first line starts with `$ `. A selection by hand also skips the prompts.
- If `jad gateway install` runs from `/usr/bin/jad` of the Debian package, the system units run that binary, and it makes no copy in `/usr/local/bin`.

### Fixed

- In a narrow column, the actions of the empty editor spilled out of the column. The actions now shrink and drop their shortcuts.
- In a narrow repo list, a chip such as "1 session" broke its text over two lines. The chip now moves to the next line as a whole.
- On a host with SELinux in enforcing mode, such as RHEL, each repo container exited at the start with "Permission denied". The containers now run with `--security-opt=label=disable` (ADR-021). Stop and start each repo after the upgrade.

## [0.3.0] - 2026-12-20

### Added

- On Linux, the network gateway lets each user in the group `jad-users` log in to their own daemon from the network (ADR-019). The user gives a user name and a password. Install it with `sudo jad gateway install`.
- If `/etc/jad/gateway.json` exists, the daemon connects to the gateway through `/run/jad/link.sock` and listens on no TCP port. `jad open` and the desktop app get their link from the gateway.
- The login page asks for the user name when it comes from the gateway.

## [0.2.9] - 2026-12-20

### Fixed

- A host repo did not find a command whose directory only `~/.zshrc` adds to `PATH`, such as `claude` of the native installer on macOS. The guest reads `PATH` from an interactive login shell now. Restart the repo after the upgrade.
- A shell session of a host repo runs your login shell, not `bash`.

## [0.2.8] - 2026-12-20

### Fixed

- The PNG icons were empty, so the desktop app, `jad.app` on macOS, and the installed web app showed no logo. They show the logo now.
- The desktop app waits up to 10 seconds for a daemon that starts, before it shows an error.
- On macOS, the error for a daemon that does not answer tells you to run `jad install --now`, not `systemctl`.

## [0.2.7] - 2026-12-20

### Added

- A desktop app for Linux and macOS shows the workbench in a window of its own, with no browser (ADR-018). It trusts only the local CA of jad. `install.sh` installs it, and `jad open` starts it. Set `JAD_DESKTOP=0` to install no app.
- `jad open --json` prints the one-time link and the local CA.

## [0.2.6] - 2026-12-19

### Added

- On macOS, `jad install` writes the app `~/Applications/jad.app` with the icon of jad. It runs `jad open`.

### Fixed

- On macOS, a new session in a large host repo failed with `too many open files`. The file watcher of the guest now uses at most half the open-file limit. After the upgrade, restart the repo.

## [0.2.5] - 2026-12-19

### Added

- `jad janitor` and the Housekeeping view show the processes and containers of jad, and the caches and leftovers that use space. `jad janitor clean --safe` removes the safe items, and an item that is not safe goes only by its ID (ADR-017).
- If a safe clean frees 5 GiB or more, `jad doctor` shows the warning `janitor`.

## [0.2.4] - 2026-12-19

### Fixed

- If a host repo runs the guest of an older build, the status bar and the MCP panel tell you to restart the repo. Before, the MCP panel failed with `chat: bad command: op "mcp_status"`.

## [0.2.3] - 2026-12-19

### Added

- In WSL2, `jad install` also trusts the local CA in the Windows root store of the user, and `jad open` opens the page in the default browser of Windows.
- In WSL2, `install.sh` stops if systemd does not run in the distribution, and gives the change to `/etc/wsl.conf`. `jad doctor` shows the checks `wsl systemd` and `tls windows`.

### Changed

- A failed tool call in the chat is collapsed and shows the first two lines of its error. Before, it opened with all of its output.

### Fixed

- If an older build of jad started the container, the status bar shows `older guest: restart the container`, and the MCP list tells you to restart the repo. Before, the chat showed `bad command: op "mcp_status"`.

## [0.2.2] - 2026-12-19

### Added

- README.md shows the logo and two screenshots of the workbench.
- A middle click on a session tab closes it without a question, unless Claude Code is active in it.
- A click on + starts a new session of the kind that the + menu marks. A long press or a right click on + opens the menu.
- The chat has an MCP list with the state of each server (ADR-016). It has Turn off, Turn on, Reconnect, Remove, Add a server, and the OAuth sign-in.
- If an MCP server asks for input, the chat shows a card with a form.
- If the repo has files of a language and its language server is on PATH, the chat offers the LSP plugin of `claude-plugins-official` for that language.
- A Claude or chat tab shows the title of its conversation, as Claude Code generates it or `/rename` sets it. A name that you give the tab comes first.
- Each repo has a mode of new chats: `jad chat-mode REPO MODE` or Mode of new chats in the Settings view. A new chat starts in that mode.
- jad runs on macOS with host repos only. The release has `jad-darwin-amd64` and `jad-darwin-arm64`, and `install.sh` installs them. `jad install` writes the LaunchAgent `io.jad.daemon` and trusts the local CA in the login keychain. The login is through `jad open` only (ADR-015).

### Changed

- The working line of a chat picks from 197 words: the spinner verbs of Claude Code and the words of jad.
- The tool rows of the chat show grey text and one chevron at the end of the row. A shell command has no Run label and no icon, an agent has no Agent label, and a successful call has no check mark.
- A new chat starts in Auto, not Manual. Set the mode of new chats to `default` to keep Manual.
- If the session tabs do not fit, the tab bar shows < and > buttons and no scrollbar. The + menu and the buttons on the right stay in view.
- If Claude loads a skill, the chat shows the text of the skill in the closed Skill row, not as a message of the user. Click the row to open it.

### Security

- A chat no longer starts a server of `.mcp.json` of the repo before you approve it in the MCP list. A changed configuration of the server needs a new approval.

### Fixed

- A new session gets the focus. Before, the focus went to the last tab before it.

## [0.2.1] - 2026-12-19

### Added

- A middle click on a session tab or an editor tab closes the tab.
- The context menu of a session tab has Close.
- If a session still runs when you close its tab, the workbench asks first. The session then gets SIGHUP, and SIGKILL after 5 seconds.
- `DELETE /v1/repos/ID/sessions/N` in the daemon API closes a session.

## [0.2.0] - 2026-12-19

### Added

- Host repos: `jad add --host DIR`, or "Run on the host, without a container" in the Add a repo dialog, runs a repo directly on the host as the systemd user unit `jad-host-ID`, with no sandbox. The agents use the own logins of the host. The workbench marks a host repo (ADR-014).
- `jad install` trusts the local CA in the NSS database of Chromium and in each Firefox profile, with `certutil`. `--trust=false` turns it off. `jad doctor` checks the trust in Chromium.
- `jad ls` shows the runtime of each repo: container or host.
- A question card in the chat for AskUserQuestion: the options of each question, multiple choice, an own answer, the preview of an option, and Skip. Claude gets the answers (ADR-013).
- The chat starts with a header: the version of Claude Code, the model with its effort, the plan of the account, and the working directory.
- The chat shows the last lines that Claude wrote on stderr when its process ends, and says to update Claude Code when it does not know a flag of the chat, as on a host repo with an old Claude Code.
- Open preview on a plan in the chat: the plan rendered as Markdown in a dialog, from the preview origin.
- In the installed app (PWA), the workbench header is the title bar of the window (Window Controls Overlay), so the icon and the name show one time.
- In the app window of `jad open` and in the installed app without the overlay, the workbench header does not show the icon and the name of the title bar again.

### Changed

- The chat composer is one box with the mode, model, effort and attach controls, an icon send button, and a Stop button while Claude works. The chat follows new output only at the end, shows Jump to latest, keeps its scroll position per session, and has copy buttons on messages.
- Session tabs show the state of the session (working, waiting for you, ready, disconnected, ended, failed) and new output in the background. A context menu renames a tab, and Compact tabs shows only icons.
- An editor without a file shows the jad mascot and Open file, Search the workspace, Review changes and Focus the agent, with their shortcuts.
- A repo in a container shows the mark "Container" beside the place of "Host · no sandbox", and the active layout button is marked.
- The chat has a compact Noir look: a two-line header, Markdown with tables and colored code blocks with a copy button, file names that open the editor, compact tool rows that group runs of one tool, one card per question that collapses to the answer, and the time and tokens under each turn.

### Fixed

- An Allow on AskUserQuestion sent no answers, so Claude went on as if the user did not answer.
- After an update from aditor, the daemon did not start: it could not decrypt the secrets that aditor stored. It now reads them and stores them again under the jad name (audit action `secret.reseal`).
- The build installs the tools of Debian bullseye from archive.debian.org, because bullseye is no longer on the Debian mirrors.
- After an update from aditor, a large home volume made the start of the daemon time out, and the next start kept the part copy. The daemon now extends the start timeout while it copies, and copies a volume again until the copy is done.

## [0.1.1] - 2026-12-18

### Added

- The workbench tab of a Claude session takes the color that /color sets in it.
- Claude as a chat: messages, streamed text, tool cards, permission prompts with Allow and Deny, Stop, and the permission mode, as an option next to the terminal UI (ADR-010).
- Compose options in the chat: a mode menu with Manual, Accept edits, Plan, and Auto, Shift+Tab and Alt+P to switch the mode, the effort, Ultracode, and the model (ADR-011).
- Attachments in the chat: images, PDF, and text files, at most 8 files and 512 KB in total, with large images scaled down.
- Past chats: a list of the past chats of Claude in a repo, and a resume of one into a new chat session.
- The agent map in the chat: the agents that Claude starts, their state, background or not, their model, and their usage.
- The prompt cache indicator in the chat: the minutes until the cache of the chat expires.
- The audit actions `chat.model`, `chat.effort`, `chat.ultracode`, `chat.send`, and `chat.resume`.

### Changed

- Breaking: the project is now jad. Run the install script, then start each repo again. docs/operator.md, section Update from aditor, gives the steps and the removal of the old volumes and images.
- At its first start, the daemon moves `~/.config/aditor` and `~/.local/state/aditor` to the jad names, removes the containers of aditor, and copies each home volume `aditor-home-ID` to `jad-home-ID`.
- The module path is `github.com/scuq/jad`, and the release files are `jad-linux-amd64` and `jad-linux-arm64`.
- The guest protocol is version 3: restart each container once after the update.
- The chat route takes bodies of up to 2 MiB. The default limit of 64 KiB no longer caps the chat, file, and secret routes.

## [0.1.0] - 2026-12-18

The first release.

### Added

- One rootless podman container for each repo, with Claude Code, Codex, and a shell, started through a systemd user unit.
- Egress through a proxy for each container, with rules that end, requests to approve, and a log.
- An encrypted secret store with grants that end, delivered to a session on request, never in the environment of podman.
- One login of Claude and Codex for all repos, set up from the workbench.
- Host folder grants that end, read-only by default, with a refusal of keys, credentials, the settings of the agents on the host, and the directories of aditor.
- The skills of the host in each container, read-only: `~/.claude/skills` for Claude Code and `~/.agents/skills` for Codex, with `aditor skills REPO off` for a repo.
- A git mode for each repo: read-only, guarded, or read-write.
- The web workbench on `127.0.0.1:7433` with TLS from a local CA, a PAM password login, and one-time links from `aditor open`: repos, terminals, an editor with a file tree, search, git diff and language servers, Markdown and image previews on their own origin, egress, secrets, and folders.
- An app window, a menu entry, and an installable PWA.
- A threat-model test suite against real podman: `make integration`.
- Release binaries for amd64 and arm64 that need glibc 2.31 or newer, and the installer `install.sh`, which also sets up the unit, linger, and the image.
- `aditor install --image` and `--linger`, and a doctor check for an image of an older recipe.
- A local layer of the image in `~/.config/aditor/image/Containerfile`, and `aditor image init` for an example.

[Unreleased]: https://github.com/scuq/jad/compare/v0.3.16...HEAD
[0.3.12]: https://github.com/scuq/jad/compare/v0.3.11...v0.3.12
[0.3.11]: https://github.com/scuq/jad/compare/v0.3.10...v0.3.11
[0.3.10]: https://github.com/scuq/jad/compare/v0.3.8...v0.3.10
[0.3.8]: https://github.com/scuq/jad/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/scuq/jad/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/scuq/jad/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/scuq/jad/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/scuq/jad/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/scuq/jad/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/scuq/jad/compare/v0.3.0...v0.3.2
[0.3.0]: https://github.com/scuq/jad/compare/v0.2.9...v0.3.0
[0.2.9]: https://github.com/scuq/jad/compare/v0.2.8...v0.2.9
[0.2.8]: https://github.com/scuq/jad/compare/v0.2.7...v0.2.8
[0.2.7]: https://github.com/scuq/jad/compare/v0.2.6...v0.2.7
[0.2.6]: https://github.com/scuq/jad/compare/v0.2.5...v0.2.6
[0.2.5]: https://github.com/scuq/jad/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/scuq/jad/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/scuq/jad/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/scuq/jad/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/scuq/jad/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/scuq/jad/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/scuq/jad/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/scuq/jad/releases/tag/v0.1.0
