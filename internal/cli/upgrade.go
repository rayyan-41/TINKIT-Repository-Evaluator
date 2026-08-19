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

			if !tool.Downloadable() {
				fmt.Printf("%s — installed externally, skipping (%s)\n", tool.Name, tool.ExternalInstall)
				continue
			}

			// Ask upstream what the newest stable release is. Comparing against
			// the catalog constant compiled into this binary -- what this used
			// to do -- meant --upgrade could never discover a newer version and
			// only ever re-pinned the lockfile to the build's own constant.
			latest, err := tools.LatestReleaseVersion(tool)
			if err != nil {
				fmt.Printf("%s — could not check for updates: %v\n", tool.Name, err)
				continue
			}

			if entry.BinaryVersion == latest {
				fmt.Printf("%s %s — already up to date\n", tool.Name, latest)
				continue
			}

			fmt.Printf("Updating %s %s → %s...", tool.Name, entry.BinaryVersion, latest)

			// Fetch the newly discovered version, not the pinned one.
			pinned := tool
			pinned.LatestVersion = latest

			if err := tools.DownloadTool(pinned, platform, toolsDir); err != nil {
				fmt.Printf(" FAILED: %v\n", err)
				continue
			}

			fmt.Println(" OK")

			lock.Tools[name] = config.ToolEntry{
				BinaryVersion:  latest,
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
