// Command aditor is the daemon and the command-line client of aditor.
package main

import (
	"fmt"
	"os"

	"github.com/scuq/aditor/internal/guestbin"
	"github.com/scuq/aditor/internal/version"
)

const usage = `usage: aditor COMMAND [ARGS]

daemon and host:
  daemon                     run the daemon in the foreground
  install [--now]            write the systemd user unit; --now also starts it
  image build [--no-cache]   build the image localhost/aditor:latest
  doctor                     check the host

repos (the daemon must run):
  status                     version and counts
  ls                         list the repos and their containers
  add DIR                    register a directory below your home directory
  rm [--volumes] REPO        unregister a stopped repo; --volumes also removes
                             its home volume and scratch directory
  start REPO                 start the container of a repo
  stop REPO                  stop and remove the container of a repo
  sessions REPO              list the sessions in the container
  session REPO [KIND]        start a session: shell (default), claude, or codex

  version                    print the version

REPO is a repo ID or the directory of a repo.
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "daemon":
		return cmdDaemon()
	case "install":
		return cmdInstall(args[1:])
	case "image":
		return cmdImage(args[1:])
	case "doctor":
		return cmdDoctor()
	case "status", "ls", "add", "rm", "start", "stop", "sessions", "session":
		return cmdClient(args[0], args[1:])
	case "version":
		fmt.Printf("aditor %s (guest %s, protocol %d)\n", version.Version, guestbin.Hash(), version.Proto)
		return 0
	case "-h", "--help", "help":
		fmt.Print(usage)
		return 0
	}
	fmt.Fprintf(os.Stderr, "aditor: unknown command %q\n%s", args[0], usage)
	return 2
}

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "aditor: "+format+"\n", a...)
	return 1
}
