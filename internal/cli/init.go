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
	Use:   "init [path]",
	Short: "Download and verify tool binaries",
	Long: `Downloads and verifies all tool binaries at their latest stable versions.
Writes tinkit.lock and default tinkit.config if none exists.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := resolveRepoPath(args); err != nil {
			return err
		}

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
			TinkitCLIVersion:  cliVersion,
			Tools:             make(map[string]config.ToolEntry),
		}

		var installed, failed []string
		var external []tools.ToolInfo

		for _, name := range toolNames {
			tool, ok := tools.GetTool(name)
			if !ok {
				continue
			}

			// Tools with no downloadable release binary are reported, not
			// attempted. Pretending otherwise is what produced a wall of 404s.
			if !tool.DownloadableOn(platform) {
				external = append(external, tool)
				continue
			}

			fmt.Printf("Downloading %s %s...", tool.Name, tool.LatestVersion)

			if err := tools.DownloadTool(tool, platform, toolsDir); err != nil {
				fmt.Printf(" FAILED: %v\n", err)
				failed = append(failed, name)
				continue
			}

			fmt.Println(" OK")
			installed = append(installed, name)

			lock.Tools[name] = config.ToolEntry{
				BinaryVersion: tool.LatestVersion,
			}
		}

		// The lockfile belongs beside the binaries it describes. Normally that
		// is the repository; under TINKIT_HOME -- the Docker image's prepared
		// directory -- the binaries live outside any repository, and writing
		// the lockfile into the build-time working directory would leave the
		// image with tools it cannot verify.
		lockDir := repoPath
		if home := tools.Home(); home != "" {
			lockDir = home
		}
		lockPath := filepath.Join(lockDir, "tinkit.lock")
		data, err := yaml.Marshal(lock)
		if err != nil {
			return fmt.Errorf("marshaling lockfile: %w", err)
		}
		if err := os.WriteFile(lockPath, data, 0644); err != nil {
			return fmt.Errorf("writing lockfile: %w", err)
		}
		fmt.Printf("Wrote %s\n", lockPath)

		if err := ensureGitignore(repoPath); err != nil {
			fmt.Printf("Warning: could not update .gitignore: %v\n", err)
		}

		fmt.Printf("\nInstalled %d of %d downloadable tools in %s\n",
			len(installed), len(installed)+len(failed), toolsDir)

		if len(external) > 0 {
			fmt.Println("\nInstall separately (no release binary is published for this platform):")
			for _, tool := range external {
				fmt.Printf("  %-16s %s\n", tool.Name, tool.ExternalInstall)
			}
		}

		// init previously exited 0 after every single download had failed,
		// reporting "Initialized 1 tools" for a cache containing nothing
		// usable. A failed install is a failed init.
		if len(failed) > 0 {
			return &InstallError{Tools: failed}
		}

		return nil
	},
}

// InstallError reports tools that were expected to install and did not.
type InstallError struct {
	Tools []string
}

func (e *InstallError) Error() string {
	return fmt.Sprintf("failed to install: %s", strings.Join(e.Tools, ", "))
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
