package cli

import (
	"fmt"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/engine"
	"github.com/rayyan-41/Tinkit/internal/output"
	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check [path]",
	Short: "Fast probe: detect languages, frameworks, and applicability",
	Long: `Fast probe (target: seconds). Detects languages, frameworks, ORMs, IaC usage.
Produces the applicability table and a size/cost estimate. Writes tinkit.check.json.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := resolveRepoPath(args); err != nil {
			return err
		}

		cfg, err := config.LoadConfig(resolveConfigPath())
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		check, err := engine.RunCheck(repoPath, cfg)
		if err != nil {
			return fmt.Errorf("running check: %w", err)
		}

		outputPath := filepath.Join(repoPath, "tinkit.check.json")
		if err := output.WriteCheckOutput(outputPath, check); err != nil {
			return fmt.Errorf("writing check output: %w", err)
		}

		fmt.Printf("Check complete: %d files, %d LOC, %d languages\n",
			check.Stats.TotalFiles, check.Stats.TotalLOC, len(check.Stats.Languages))
		fmt.Printf("Organization: %s (%s confidence)\n",
			check.CodeOrganization.Style, check.CodeOrganization.Confidence)
		fmt.Printf("Output written to: %s\n", outputPath)

		return nil
	},
}
