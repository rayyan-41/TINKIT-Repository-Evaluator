package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	withCodeql bool
	yesFlag    bool
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Download and verify tool binaries",
	Long: `Downloads and verifies all tool binaries at their latest stable versions.
Writes tinkit.lock and default tinkit.config if none exists.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("tinkit init (not yet implemented)")
		return nil
	},
}

func init() {
	initCmd.Flags().BoolVar(&withCodeql, "with-codeql", false, "also download CodeQL CLI bundle (requires GHAS license for private repos)")
	initCmd.Flags().BoolVar(&yesFlag, "yes", false, "skip interactive confirmations")
}
