package main

import (
	"os"

	"github.com/rayyan-41/Tinkit/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
