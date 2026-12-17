// Command aditor-guest is process 1 of each repo container.
package main

import (
	"fmt"
	"os"

	"github.com/scuq/aditor/internal/guest"
	"github.com/scuq/aditor/internal/version"
)

const usage = `usage: aditor-guest COMMAND

commands:
  run                serve as process 1 of a repo container
  connect HOST PORT  tunnel stdin and stdout to HOST:PORT through the
                     egress proxy (the ProxyCommand of ssh)
  version            print the version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		if err := guest.New(guest.DefaultConfig()).Run(); err != nil {
			fmt.Fprintf(os.Stderr, "aditor-guest: %v\n", err)
			os.Exit(1)
		}
	case "connect":
		if len(os.Args) != 4 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		if err := guest.Connect(guest.DefaultConfig().EgressSocket, os.Args[2], os.Args[3], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "aditor-guest: %v\n", err)
			os.Exit(1)
		}
	case "version":
		fmt.Printf("aditor-guest %s (protocol %d)\n", version.Version, version.Proto)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "aditor-guest: unknown command %q\n%s", os.Args[1], usage)
		os.Exit(2)
	}
}
