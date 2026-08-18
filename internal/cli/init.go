package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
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
		platform := tools.DetectPlatform()
		fmt.Printf("Platform: %s\n", platform)

		toolsDir := tools.GetBinDir(repoPath)
		if err := tools.EnsureBinDir(repoPath); err != nil {
			return fmt.Errorf("creating bin dir: %w", err)
		}

		configPath := filepath.Join(repoPath, "tinkit.config")
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			cfg := config.DefaultConfig()
			data, err := yaml.Marshal(cfg)
			if err != nil {
				return fmt.Errorf("marshaling default config: %w", err)
			}
			if err := os.WriteFile(configPath, data, 0644); err != nil {
				return fmt.Errorf("writing default config: %w", err)
			}
			fmt.Println("Created default tinkit.config")
		}

		toolNames := tools.GetRequiredTools()
		sort.Strings(toolNames)

		if withCodeql {
			toolNames = append(toolNames, "codeql")
		}

		if withCodeql {
			codeqlTool, _ := tools.GetTool("codeql")
			if codeqlTool.RequiresLicense {
				fmt.Printf("\nWARNING: %s\n\n", codeqlTool.LicenseWarning)
				if !yesFlag {
					fmt.Print("Do you accept the license terms? [y/N] ")
					reader := bufio.NewReader(os.Stdin)
					answer, _ := reader.ReadString('\n')
					answer = strings.TrimSpace(strings.ToLower(answer))
					if answer != "y" && answer != "yes" {
						fmt.Println("Skipping CodeQL installation.")
						toolNames = removeString(toolNames, "codeql")
					}
				}
			}
		}

		lock := &config.TinkitLock{
			LockSchemaVersion: schema.LockSchemaVersion,
			TinkitCLIVersion:  "0.1.0",
			Tools:             make(map[string]config.ToolEntry),
		}

		for _, name := range toolNames {
			tool, ok := tools.GetTool(name)
			if !ok {
				continue
			}

			fmt.Printf("Downloading %s %s...", tool.Name, tool.LatestVersion)

			if err := tools.DownloadTool(tool, platform, toolsDir); err != nil {
				fmt.Printf(" FAILED: %v\n", err)
				continue
			}

			fmt.Println(" OK")

			lock.Tools[name] = config.ToolEntry{
				BinaryVersion: tool.LatestVersion,
			}
		}

		lockPath := filepath.Join(repoPath, "tinkit.lock")
		data, err := yaml.Marshal(lock)
		if err != nil {
			return fmt.Errorf("marshaling lockfile: %w", err)
		}
		if err := os.WriteFile(lockPath, data, 0644); err != nil {
			return fmt.Errorf("writing lockfile: %w", err)
		}
		fmt.Println("Wrote tinkit.lock")

		if err := ensureGitignore(repoPath); err != nil {
			fmt.Printf("Warning: could not update .gitignore: %v\n", err)
		}

		fmt.Printf("\nInitialized %d tools in %s\n", len(lock.Tools), toolsDir)
		return nil
	},
}

func init() {
	initCmd.Flags().BoolVar(&withCodeql, "with-codeql", false, "also download CodeQL CLI bundle (requires GHAS license for private repos)")
	initCmd.Flags().BoolVar(&yesFlag, "yes", false, "skip interactive confirmations")
}

func ensureGitignore(repoPath string) error {
	gitignorePath := filepath.Join(repoPath, ".gitignore")

	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	content := string(data)
	if strings.Contains(content, ".tinkit/") {
		return nil
	}

	if len(data) > 0 && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += ".tinkit/\n"

	return os.WriteFile(gitignorePath, []byte(content), 0644)
}

func removeString(slice []string, s string) []string {
	var result []string
	for _, v := range slice {
		if v != s {
			result = append(result, v)
		}
	}
	return result
}
