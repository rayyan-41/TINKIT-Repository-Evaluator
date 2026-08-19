package cli

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	cfgFile   string
	repoPath  string
	verbose   bool
	jsonLog   bool
)

var rootCmd = &cobra.Command{
	Use:   "tinkit",
	Short: "Deterministic repository analysis toolkit",
	Long: `Tinkit is a deterministic, open-source toolkit that analyzes code
repositories using established static-analysis tools and produces structured
output for humans and LLMs.`,
	// A structured config error (§12) is meant to be read, or parsed by an
	// orchestrating agent. Cobra's default behaviour prints it once, appends a
	// usage dump, and Execute prints it a second time — burying the structure in
	// noise. Commands own their error output instead.
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: tinkit.config)")
	rootCmd.PersistentFlags().StringVar(&repoPath, "path", ".", "path to repository root")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "enable verbose output")
	rootCmd.PersistentFlags().BoolVar(&jsonLog, "json-log", false, "output logs as JSON")

	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(scanCmd)
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(upgradeCmd)
}

func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(rootCmd.ErrOrStderr(), err)
		return err
	}
	return nil
}

// resolveConfigPath returns the config file to load. --config wins; otherwise
// tinkit.config is picked up from the repo root, which is where `tinkit init`
// writes it and where design doc §3's on-disk layout places it. Without this
// fallback the flag's empty default meant a repo's tinkit.config was never
// read at all — so neither its settings nor its validation errors applied.
func resolveConfigPath() string {
	if cfgFile != "" {
		return cfgFile
	}
	return filepath.Join(repoPath, "tinkit.config")
}

// exitCoder is implemented by errors that map to a specific CLI exit code from
// design doc §5.
type exitCoder interface {
	ExitCode() int
}

// ExitCodeFor resolves an error to its documented exit code, unwrapping through
// any fmt.Errorf %w chain. Defaults to 1 (general failure).
func ExitCodeFor(err error) int {
	if err == nil {
		return 0
	}
	var ec exitCoder
	if errors.As(err, &ec) {
		return ec.ExitCode()
	}
	return 1
}
