// Command jad is the daemon and the command-line client of jad.
package main

import (
	"fmt"
	"os"

	"github.com/scuq/jad/internal/guestbin"
	"github.com/scuq/jad/internal/version"
)

const usage = `usage: jad COMMAND [ARGS]

daemon and host:
  daemon [--listen ADDR] [--pam-service NAME]
                             run the daemon in the foreground; the web
                             interface listens on ADDR (127.0.0.1:7433)
  open [--print]             log in to the web interface in the browser with
                             a one-time link; --print only prints the link
  install [--now] [--image MODE] [--linger=false] [--trust=false]
                             write the unit, turn on linger, trust the local
                             CA in Chromium and Firefox, build the image if
                             needed; --now also (re)starts the daemon. On
                             macOS: write the launch agent and trust the
                             local CA in the login keychain
  gateway install            as root on Linux: install the network gateway, so
                             each user in the group jad-users logs in to their
                             own daemon from the network; the daemons then
                             listen on no TCP port
  gateway [--config FILE]    run the gateway (jad-gateway.service runs it)
  login-helper               check a password of the gateway through PAM, as
                             root (jad-login.socket runs it)
  image build [--no-cache]   build the base image, then ~/.config/jad/image/
                             on top of it, as localhost/jad:latest
  image init                 write an example overlay Containerfile
  doctor                     check the host
  janitor [--days N] [--json]
                             show the processes and containers of jad, and
                             the caches and leftovers that use space; Claude
                             data older than N days (30) is old
  janitor clean [--safe] [--days N] [--yes] [ID...]
                             remove the items with the IDs; --safe also
                             removes each safe item. Items of a repo whose
                             container runs stay

repos (the daemon must run):
  status                     version and counts
  ls                         list the repos and their containers
  add [--host] DIR           register a directory below your home directory;
                             --host runs it on the host, without a container
                             and its sandbox
  rm [--volumes] REPO        unregister a stopped repo; --volumes also removes
                             its home volume and scratch directory
  start REPO                 start the container of a repo
  stop REPO                  stop and remove the container of a repo
  sessions REPO              list the sessions in the container
  session REPO [KIND]        start a session: shell (default), claude, or codex

egress (the daemon must run):
  egress ls REPO|--all       the rules of a repo, default rules first, then
                             the rules for all repos; --all: only those
  egress allow [--for LIFE] [--private] REPO|--all HOST[:PORT]
                             let the repo, or with --all each repo, reach
                             HOST:PORT; PORT is 443 if not given, * for any
                             port; .HOST also matches each subdomain
  egress revoke REPO|--all RULE
                             remove a rule and close its connections
  egress extend [--for LIFE] REPO|--all RULE
                             give a rule a new lifetime, counted from now
  egress share REPO RULE     make a rule of the repo a rule for all repos
  egress log REPO            the last connections of a repo
  egress requests            the connections that wait for an answer
  egress answer [--for LIFE] [--all] REQUEST allow|deny
                             answer a request within 30 seconds; --all
                             allows it with a rule for all repos

secrets (the daemon must run):
  secret ls                  the secrets of the store, without values
  secret set NAME            add a secret or change its value; the value comes
                             from stdin, or from a prompt on a terminal
  secret rm NAME             remove a secret and all its grants
  secret grants [REPO]       the grants of a repo, or of all repos
  secret grant [--for LIFE] REPO NAME
                             let the repo read the secret
  secret revoke REPO GRANT   end a grant now
  secret extend [--for LIFE] REPO GRANT
                             give a grant a new lifetime, counted from now
  secret requests            the secrets that the containers ask for
  secret answer [--for LIFE] REQUEST allow|deny
                             answer a request within 30 seconds

logins of the agents (the daemon must run):
  login ls REPO              the logins of the agents of a repo
  login set REPO AGENT KIND SECRET
                             give the agent (claude or codex) its login from
                             the secret; KIND is claude-token, anthropic-key,
                             or openai-key
  login rm REPO AGENT        remove the login of the agent

host folders (the daemon must run):
  folder ls REPO             the folder grants of a repo
  folder grant [--for LIFE] [--write] REPO DIR
                             show DIR, below the home directory, at
                             /folders/NAME in the container; read-only
                             unless --write; LIFE is 1h by default. DIR can
                             be another repo: read-only, not permanent
  folder revoke REPO GRANT   end a folder grant now
  folder extend [--for LIFE] REPO GRANT
                             give a folder grant a new end

port forwards (the daemon must run):
  port ls REPO               the ports that listen in the container, and
                             their forwards
  port add [--host-port N] REPO PORT
                             give PORT of the container on 127.0.0.1 of the
                             host, on the same port or a free one; on the
                             gateway also on its forward origin, port 7435
  port rm REPO PORT          end the forward and its connections

test containers (the daemon must run):
  test ls [REPO]             the test containers, of all repos or of one
  test start [--for LIFE] [--port N]... [--podman] REPO
                             start a test container of the repo, NAME-test:
                             the same image with sshd, which only the repo
                             reaches, with "ssh NAME-test" and the ports N;
                             LIFE is 15m, 1h (default), 4h, or 8h; --podman
                             lets podman run nested containers in it
  test extend [--for LIFE] TEST
                             give a test container a new end, from now
  test end TEST              stop and remove a test container now

git mode (the daemon must run):
  git-mode REPO MODE         set the access of the container to .git: read-only,
                             guarded (hooks and config read-only), or
                             read-write; it applies at the next start
  skills REPO on|off         mount ~/.claude/skills and ~/.agents/skills of the
                             host read-only; on by default; next start
  chat-mode REPO MODE        the permission mode of a new chat: default,
                             acceptEdits, plan, or auto; auto by default

LIFE is 5m, 15m, 1h, stop (until the container stops), or permanent.

  version                    print the version

REPO is a repo ID, the name of one repo, or the directory of a repo.
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "gateway":
		return cmdGateway(args[1:])
	case "login-helper":
		return cmdLoginHelper(args[1:])
	case "daemon":
		return cmdDaemon(args[1:])
	case "open":
		return cmdOpen(args[1:])
	case "install":
		return cmdInstall(args[1:])
	case "image":
		return cmdImage(args[1:])
	case "doctor":
		return cmdDoctor()
	case "janitor":
		return cmdJanitor(args[1:])
	case "egress":
		return cmdEgress(args[1:])
	case "secret":
		return cmdSecret(args[1:])
	case "login":
		return cmdLogin(args[1:])
	case "folder":
		return cmdFolder(args[1:])
	case "test":
		return cmdTest(args[1:])
	case "port":
		return cmdPort(args[1:])
	case "git-mode":
		return cmdGitMode(args[1:])
	case "skills":
		return cmdSkills(args[1:])
	case "chat-mode":
		return cmdChatMode(args[1:])
	case "status", "ls", "add", "rm", "start", "stop", "sessions", "session":
		return cmdClient(args[0], args[1:])
	case "version":
		fmt.Printf("jad %s (guest %s, protocol %d)\n", version.Version, guestbin.Hash(), version.Proto)
		return 0
	case "-h", "--help", "help":
		fmt.Print(usage)
		return 0
	}
	fmt.Fprintf(os.Stderr, "jad: unknown command %q\n%s", args[0], usage)
	return 2
}

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "jad: "+format+"\n", a...)
	return 1
}
