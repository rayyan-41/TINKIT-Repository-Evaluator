package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Fast probe: detect languages, frameworks, and applicability",
	Long: `Fast probe (target: seconds). Detects languages, frameworks, ORMs, IaC usage.
Produces the applicability table and a size/cost estimate. Writes tinkit.check.json.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("tinkit check (not yet implemented)")
		return nil
	},
}
