// Command aditor-guest is process 1 of each repo container.
package main

import (
	"fmt"
	"os"

	"github.com/scuq/aditor/internal/version"
)

const usage = `usage: aditor-guest COMMAND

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
		fmt.Printf("aditor-guest %s (protocol %d)\n", version.Version, version.Proto)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "aditor-guest: unknown command %q\n%s", os.Args[1], usage)
		os.Exit(2)
	}
}
