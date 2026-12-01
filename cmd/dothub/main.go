package main

import (
	"fmt"
	"os"

	"github.com/zephyrPr1me/dothub-core/internal/cli"
)

// Set by -ldflags at build time.
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Printf("dothub %s (commit %s, built %s)\n", version, commit, buildTime)
		return
	}

	// Inject version into the CLI package so the tui command can display it.
	cli.Version = version

	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
