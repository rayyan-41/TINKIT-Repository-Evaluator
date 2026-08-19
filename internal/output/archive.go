package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// ArchiveRun snapshots a completed run into .tinkit/runs/{ts}_T{n}_{sha}/.
//
// Per design doc §11 the run directory mirrors the manifest *and* the shard
// structure, not the shards alone: `tinkit diff` resolves every ref form (run
// number, git ref, run directory name) by reading <runDir>/tinkit.json, so a
// run archived without its manifest is unreadable to the diff engine.
func ArchiveRun(runsDir, timestamp string, runNumber int, sha string, manifest *schema.TinkitManifest, latestDir string) error {
	dirName := fmt.Sprintf("%s_T%d_%s", timestamp, runNumber, sha)
	destDir := filepath.Join(runsDir, dirName)

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("creating run archive dir: %w", err)
	}

	if err := copyDir(latestDir, destDir); err != nil {
		return fmt.Errorf("copying shard tree: %w", err)
	}

	if manifest == nil {
		return fmt.Errorf("archiving run %s: manifest is nil", dirName)
	}

	archived := rebaseManifestPaths(manifest)

	if err := writeJSON(filepath.Join(destDir, "tinkit.json"), archived); err != nil {
		return fmt.Errorf("archiving manifest: %w", err)
	}

	md := RenderManifestMarkdown(archived)
	if err := os.WriteFile(filepath.Join(destDir, "tinkit.md"), []byte(md), 0644); err != nil {
		return fmt.Errorf("archiving manifest markdown: %w", err)
	}

	return nil
}

// rebaseManifestPaths rewrites category pointers so an archived manifest
// addresses the snapshot sitting beside it rather than .tinkit/latest/.
//
// ArchiveRun flattens .tinkit/latest/* into the run directory, so a manifest
// copied verbatim would point every category at the *current* latest run --
// silently describing different content than the archive it lives in. The
// caller's manifest is left untouched; the root copy keeps its repo-relative
// paths.
func rebaseManifestPaths(m *schema.TinkitManifest) *schema.TinkitManifest {
	const latestPrefix = ".tinkit/latest/"

	clone := *m
	clone.Categories = make(map[string]schema.CategoryInfo, len(m.Categories))
	for name, info := range m.Categories {
		info.Path = strings.TrimPrefix(info.Path, latestPrefix)
		info.Index = strings.TrimPrefix(info.Index, latestPrefix)
		if len(info.Shards) > 0 {
			shards := make([]string, len(info.Shards))
			copy(shards, info.Shards)
			info.Shards = shards
		}
		clone.Categories[name] = info
	}
	return &clone
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		destPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(destPath, info.Mode())
		}

		return copyFile(path, destPath)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	return nil
}

func ParseRunDirName(dirName string) (timestamp string, runNumber int, sha string, err error) {
	parts := strings.SplitN(dirName, "_T", 2)
	if len(parts) != 2 {
		return "", 0, "", fmt.Errorf("invalid run dir name format: %s", dirName)
	}
	timestamp = parts[0]

	rest := parts[1]
	dashIdx := strings.Index(rest, "_")
	if dashIdx < 0 {
		return "", 0, "", fmt.Errorf("invalid run dir name format: %s", dirName)
	}

	n := 0
	for _, c := range rest[:dashIdx] {
		if c < '0' || c > '9' {
			return "", 0, "", fmt.Errorf("invalid run number in: %s", dirName)
		}
		n = n*10 + int(c-'0')
	}

	sha = rest[dashIdx+1:]
	return timestamp, n, sha, nil
}
