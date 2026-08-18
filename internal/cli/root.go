package cli

import (
	"fmt"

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
