package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/tools"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	toolsOnly    bool
	datasetsOnly bool
)

var upgradeCmd = &cobra.Command{
	Use:   "--upgrade",
	Short: "Fetch latest stable versions of pinned tools/datasets",
	Long: `Fetches latest stable versions of pinned tools/datasets, updates tinkit.lock.
Never runs automatically. Forces a fresh tinkit check afterward.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		platform := tools.DetectPlatform()
		fmt.Printf("Platform: %s\n", platform)

		lockPath := filepath.Join(repoPath, "tinkit.lock")
		lock, err := config.LoadLock(lockPath)
		if err != nil {
			return fmt.Errorf("loading lockfile: %w (run 'tinkit init' first)", err)
		}

		toolsDir := tools.GetBinDir(repoPath)

		toolNames := make([]string, 0, len(lock.Tools))
		for name := range lock.Tools {
			toolNames = append(toolNames, name)
		}
		sort.Strings(toolNames)

		updated := 0
		for _, name := range toolNames {
			entry := lock.Tools[name]
			tool, ok := tools.GetTool(name)
			if !ok {
				continue
			}

			if entry.BinaryVersion == tool.LatestVersion {
				fmt.Printf("%s %s — already up to date\n", tool.Name, tool.LatestVersion)
				continue
			}

			fmt.Printf("Updating %s %s → %s...", tool.Name, entry.BinaryVersion, tool.LatestVersion)

			if err := tools.DownloadTool(tool, platform, toolsDir); err != nil {
				fmt.Printf(" FAILED: %v\n", err)
				continue
			}

			fmt.Println(" OK")

			lock.Tools[name] = config.ToolEntry{
				BinaryVersion:  tool.LatestVersion,
				DatasetVersion: entry.DatasetVersion,
				Enabled:        entry.Enabled,
				Grammars:       entry.Grammars,
			}
			updated++
		}

		if updated > 0 {
			data, err := yaml.Marshal(lock)
			if err != nil {
				return fmt.Errorf("marshaling lockfile: %w", err)
			}
			if err := os.WriteFile(lockPath, data, 0644); err != nil {
				return fmt.Errorf("writing lockfile: %w", err)
			}
			fmt.Printf("\nUpdated %d tools. Wrote tinkit.lock\n", updated)
			fmt.Println("Run 'tinkit check' to refresh applicability table.")
		} else {
			fmt.Println("\nAll tools already up to date.")
		}

		return nil
	},
}

func init() {
	upgradeCmd.Flags().BoolVar(&toolsOnly, "tools-only", false, "only update tool binaries")
	upgradeCmd.Flags().BoolVar(&datasetsOnly, "datasets-only", false, "only update datasets")
}
