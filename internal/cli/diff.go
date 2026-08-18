package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var diffCmd = &cobra.Command{
	Use:   "diff [ref1] [ref2]",
	Short: "Compare two scan runs",
	Long: `Compares two scan runs. Defaults to the two most recent runs in .tinkit/runs/
if no refs given. Refs may be run numbers (T4, T7), git refs, or explicit filenames.
Writes tinkit.diff.json and tinkit.diff.md.`,
	Args: cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("tinkit diff (not yet implemented)")
		return nil
	},
}
