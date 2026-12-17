// Command aditor is the daemon and the command-line client of aditor.
package main

import (
	"fmt"
	"os"

	"github.com/scuq/aditor/internal/guestbin"
	"github.com/scuq/aditor/internal/version"
)

const usage = `usage: aditor COMMAND

commands:
  version    print the version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Printf("aditor %s (guest %s, protocol %d)\n", version.Version, guestbin.Hash(), version.Proto)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "aditor: unknown command %q\n%s", os.Args[1], usage)
		os.Exit(2)
	}
}
