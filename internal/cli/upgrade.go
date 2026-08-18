package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	toolsOnly     bool
	datasetsOnly  bool
)

var upgradeCmd = &cobra.Command{
	Use:   "--upgrade",
	Short: "Fetch latest stable versions of pinned tools/datasets",
	Long: `Fetches latest stable versions of pinned tools/datasets, updates tinkit.lock.
Never runs automatically. Forces a fresh tinkit check afterward.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("tinkit --upgrade (not yet implemented)")
		return nil
	},
}

func init() {
	upgradeCmd.Flags().BoolVar(&toolsOnly, "tools-only", false, "only update tool binaries")
	upgradeCmd.Flags().BoolVar(&datasetsOnly, "datasets-only", false, "only update datasets")
}
