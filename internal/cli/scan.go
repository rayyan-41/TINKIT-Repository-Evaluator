package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var scanMode string

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Full analysis run using applicable tool adapters",
	Long: `Full analysis run. Reads tinkit.check.json (runs check first if missing/stale)
and tinkit.lock. Executes all applicable stages. Writes tinkit.json, tinkit.md,
and archives a copy to .tinkit/runs/.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("tinkit scan (not yet implemented)")
		return nil
	},
}

func init() {
	scanCmd.Flags().StringVar(&scanMode, "mode", "auto", "scan mode: auto, fast, or complete")
}
