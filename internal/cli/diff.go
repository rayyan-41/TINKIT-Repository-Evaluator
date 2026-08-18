package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/engine"
	"github.com/rayyan-41/Tinkit/internal/output"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/spf13/cobra"
)

var diffCmd = &cobra.Command{
	Use:   "diff [ref1] [ref2]",
	Short: "Compare two scan runs",
	Long: `Compares two scan runs, shard by shard. Defaults to the two most recent runs
in .tinkit/runs/ if no refs given. Refs may be run numbers (T4, T7), git refs,
or explicit run directory names. Writes tinkit.diff.json and tinkit.diff.md.`,
	Args: cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		tinkitDir := filepath.Join(repoPath, ".tinkit")
		runsDir := filepath.Join(tinkitDir, "runs")

		var fromRef, toRef string
		var fromManifest, toManifest *schema.TinkitManifest

		if len(args) == 0 {
			fromDir, toDir, err := engine.GetLatestRuns(runsDir)
			if err != nil {
				return fmt.Errorf("finding latest runs: %w", err)
			}
			fromRef = fromDir
			toRef = toDir

			fromManifest, err = engine.LoadManifestFromRunDir(runsDir, fromDir)
			if err != nil {
				return fmt.Errorf("loading from manifest: %w", err)
			}
			toManifest, err = engine.LoadManifestFromRunDir(runsDir, toDir)
			if err != nil {
				return fmt.Errorf("loading to manifest: %w", err)
			}
		} else if len(args) == 1 {
			return fmt.Errorf("expected 0 or 2 refs, got 1")
		} else {
			var err error
			fromRef, fromManifest, err = engine.ResolveRef(runsDir, args[0])
			if err != nil {
				return fmt.Errorf("resolving ref %q: %w", args[0], err)
			}

			toRef, toManifest, err = engine.ResolveRef(runsDir, args[1])
			if err != nil {
				return fmt.Errorf("resolving ref %q: %w", args[1], err)
			}
		}

		fromDir := filepath.Join(runsDir, fromRef)
		toDir := filepath.Join(runsDir, toRef)

		diff, err := engine.RunDiff(fromManifest, toManifest, fromDir, toDir)
		if err != nil {
			return fmt.Errorf("running diff: %w", err)
		}

		diffPath := filepath.Join(repoPath, "tinkit.diff.json")
		if err := output.WriteDiffOutput(diffPath, diff); err != nil {
			return fmt.Errorf("writing diff output: %w", err)
		}

		diffMd := output.RenderDiffMarkdown(diff)
		if err := os.WriteFile(filepath.Join(repoPath, "tinkit.diff.md"), []byte(diffMd), 0644); err != nil {
			return fmt.Errorf("writing diff markdown: %w", err)
		}

		fmt.Printf("Diff: %s → %s\n", diff.Compared.From, diff.Compared.To)
		fmt.Printf("Summary: %d new, %d resolved, %d modified, %d unchanged\n",
			diff.Summary.New, diff.Summary.Resolved, diff.Summary.Modified, diff.Summary.Unchanged)
		fmt.Printf("Output: tinkit.diff.json, tinkit.diff.md\n")

		return nil
	},
}
