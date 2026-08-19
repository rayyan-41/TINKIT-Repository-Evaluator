package main

import (
	"os"

	"github.com/rayyan-41/Tinkit/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		// §5 assigns distinct exit codes: 2 config/lockfile invalid, 3 stage
		// failure, 4 lockfile/tool mismatch. CI gates on these, so an
		// unconditional exit(1) makes them indistinguishable.
		os.Exit(cli.ExitCodeFor(err))
	}
}
