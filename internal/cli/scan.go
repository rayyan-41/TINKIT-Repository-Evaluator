package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/engine"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
	"github.com/spf13/cobra"
)

var scanMode string

var scanCmd = &cobra.Command{
	Use:   "scan [path]",
	Short: "Full analysis run using applicable tool adapters",
	Long: `Full analysis run. Reads tinkit.check.json (runs check first if missing/stale)
and tinkit.lock. Executes all applicable stages. Writes tinkit.json, tinkit.md,
and archives a copy to .tinkit/runs/.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := resolveRepoPath(args); err != nil {
			return err
		}

		cfg, err := config.LoadConfig(resolveConfigPath())
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		if scanMode != "" {
			cfg.Mode = scanMode
		}

		checkPath := filepath.Join(repoPath, "tinkit.check.json")
		checkData, err := os.ReadFile(checkPath)
		if err != nil {
			return fmt.Errorf("reading tinkit.check.json: %w (run 'tinkit check' first)", err)
		}

		check := &schema.TinkitCheck{}
		if err := json.Unmarshal(checkData, check); err != nil {
			return fmt.Errorf("parsing tinkit.check.json: %w", err)
		}

		lockPath := filepath.Join(repoPath, "tinkit.lock")
		lock, _ := config.LoadLock(lockPath)

		if lock != nil {
			platform := tools.DetectPlatform()
			if err := tools.VerifyCache(repoPath, lock, platform); err != nil {
				fmt.Fprintf(os.Stderr, "Lockfile mismatch (exit code 4): %v\n", err)
				os.Exit(4)
			}
		}

		result, err := engine.RunScan(repoPath, check, lock, cfg)
		if err != nil {
			if stageErr, ok := err.(*engine.ScanStageError); ok {
				fmt.Fprintf(os.Stderr, "Scan failed: stage %s — %s\n", stageErr.Category, stageErr.Reason)
				os.Exit(3)
			}
			return fmt.Errorf("running scan: %w", err)
		}

		fmt.Printf("Scan complete: run T%d\n", result.Manifest.Run.RunNumber)
		fmt.Printf("Categories scanned: %d\n", len(result.Manifest.Categories))
		fmt.Printf("Output: tinkit.json, tinkit.md, .tinkit/latest/\n")

		return nil
	},
}

func init() {
	scanCmd.Flags().StringVar(&scanMode, "mode", "auto", "scan mode: auto, fast, or complete")
}
