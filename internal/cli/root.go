package cli

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	cfgFile  string
	repoPath string
	verbose  bool
	jsonLog  bool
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

	rootCmd.SetVersionTemplate("tinkit {{.Version}}\n")

	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(scanCmd)
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(upgradeCmd)
}

// cliVersion is the release this binary was built from, or "dev" for a local
// build. `tinkit init` records it in the lockfile, which is a provenance record
// -- it said "0.1.0" on every build ever made, including the v0.9 release.
var cliVersion = "dev"

// SetVersion records the build stamp linked into the binary so `tinkit
// --version` can report it. Called from main before Execute.
func SetVersion(version, commit string) {
	cliVersion = version
	rootCmd.Version = version + " (" + commit + ")"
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

// resolveRepoPath settles the repository to operate on.
//
// The documented surface is --path (design doc §5), but `tinkit scan ./repo` is
// what anyone reaching for the tool types first, and cobra accepts stray
// positional arguments by default -- so that invocation used to be accepted and
// silently scan the current directory instead. Reporting on the wrong tree
// without saying so is worse than either honouring the argument or rejecting
// it, so the positional form is accepted as an alias, and a conflict between
// the two is an error rather than a silent preference.
func resolveRepoPath(args []string) error {
	if len(args) == 0 {
		return nil
	}
	if repoPathFlagSet() && filepath.Clean(args[0]) != filepath.Clean(repoPath) {
		return fmt.Errorf("conflicting repository paths: --path %q and positional %q", repoPath, args[0])
	}
	repoPath = args[0]
	return nil
}

// repoPathFlagSet reports whether --path was given explicitly, as opposed to
// sitting at its default.
func repoPathFlagSet() bool {
	return rootCmd.PersistentFlags().Changed("path")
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
