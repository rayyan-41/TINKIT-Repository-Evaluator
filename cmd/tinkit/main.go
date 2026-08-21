package main

import (
	"os"

	"github.com/rayyan-41/Tinkit/internal/cli"
)

// version and commit are set at link time by the Makefile and the release
// workflow (-X main.version=... -X main.commit=...). They were injected into a
// main package that declared neither, so the linker silently discarded them and
// no build has ever been able to say which release it is.
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	cli.SetVersion(version, commit)
	if err := cli.Execute(); err != nil {
		// §5 assigns distinct exit codes: 2 config/lockfile invalid, 3 stage
		// failure, 4 lockfile/tool mismatch. CI gates on these, so an
		// unconditional exit(1) makes them indistinguishable.
		os.Exit(cli.ExitCodeFor(err))
	}
}
