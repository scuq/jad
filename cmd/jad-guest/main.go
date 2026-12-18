// Command jad-guest is process 1 of each repo container. Under the names
// creds and request, it is the client of req.sock for the processes in the
// container.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/scuq/jad/internal/guest"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/version"
)

const usage = `usage: jad-guest COMMAND

commands:
  run                serve as process 1 of a repo container
  run-host RUNDIR WORKDIR
                     serve a repo on the host, with the sockets in RUNDIR
                     (ADR-014)
  connect HOST PORT  tunnel stdin and stdout to HOST:PORT through the
                     egress proxy (the ProxyCommand of ssh)
  creds get NAME     print the secret NAME, if a grant is in force
  request secret NAME
                     ask the user for a grant of the secret NAME and wait
                     up to 30 seconds for the answer
  version            print the version

As creds or request, the command name is the first word.
`

func main() {
	args := os.Args[1:]
	// The container has this binary also as /usr/local/bin/creds and
	// /usr/local/bin/request.
	if name := filepath.Base(os.Args[0]); name == "creds" || name == "request" {
		args = append([]string{name}, args...)
	}
	os.Exit(run(args))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	cfg := guest.DefaultConfig()
	switch args[0] {
	case "run":
		if err := guest.New(cfg).Run(); err != nil {
			fmt.Fprintf(os.Stderr, "jad-guest: %v\n", err)
			return 1
		}
	case "run-host":
		if len(args) != 3 || !filepath.IsAbs(args[1]) || !filepath.IsAbs(args[2]) {
			fmt.Fprint(os.Stderr, usage)
			return 2
		}
		guest.SetHostEnv(args[1])
		if err := guest.New(guest.HostConfig(args[1], args[2])).Run(); err != nil {
			fmt.Fprintf(os.Stderr, "jad-guest: %v\n", err)
			return 1
		}
	case "connect":
		if len(args) != 3 {
			fmt.Fprint(os.Stderr, usage)
			return 2
		}
		if err := guest.Connect(cfg.EgressSocket, args[1], args[2], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "jad-guest: %v\n", err)
			return 1
		}
	case "creds":
		if len(args) != 3 || args[1] != "get" {
			fmt.Fprintln(os.Stderr, "usage: creds get NAME")
			return 2
		}
		rep, err := guest.SecretCall(cfg.ReqSocket, proto.SecretCall{Op: proto.OpSecretGet, Name: args[2]})
		if err != nil {
			fmt.Fprintf(os.Stderr, "creds: %s: %v (ask with: request secret %s)\n", args[2], err, args[2])
			return 1
		}
		_, err = os.Stdout.Write(rep.Value)
		clear(rep.Value)
		if err != nil {
			return 1
		}
	case "request":
		if len(args) != 3 || args[1] != "secret" {
			fmt.Fprintln(os.Stderr, "usage: request secret NAME")
			return 2
		}
		fmt.Fprintf(os.Stderr, "request: waiting for the answer of the user to secret %s\n", args[2])
		rep, err := guest.SecretCall(cfg.ReqSocket, proto.SecretCall{Op: proto.OpSecretRequest, Name: args[2]})
		if err != nil {
			fmt.Fprintf(os.Stderr, "request: %s: %v\n", args[2], err)
			return 1
		}
		switch {
		case rep.UntilStop:
			fmt.Fprintf(os.Stderr, "request: %s is granted until the container stops; read it with: creds get %s\n", args[2], args[2])
		case rep.Until == 0:
			fmt.Fprintf(os.Stderr, "request: %s is granted with no time limit; read it with: creds get %s\n", args[2], args[2])
		default:
			fmt.Fprintf(os.Stderr, "request: %s is granted until %s; read it with: creds get %s\n", args[2], time.Unix(rep.Until, 0).Format(time.TimeOnly), args[2])
		}
	case "version":
		fmt.Printf("jad-guest %s (protocol %d)\n", version.Version, version.Proto)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "jad-guest: unknown command %q\n%s", args[0], usage)
		return 2
	}
	return 0
}
