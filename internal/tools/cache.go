package tools

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/config"
)

func GetBinDir(repoPath string) string {
	return filepath.Join(repoPath, ".tinkit", "bin")
}

func IsToolCached(repoPath, toolName string, platform Platform) bool {
	binDir := GetBinDir(repoPath)
	tool, ok := ToolCatalog[toolName]
	if !ok {
		return false
	}

	binaryName := tool.BinaryName + platform.BinaryExt()
	binaryPath := filepath.Join(binDir, binaryName)

	_, err := os.Stat(binaryPath)
	return err == nil
}

func GetCachedToolPath(repoPath, toolName string, platform Platform) string {
	binDir := GetBinDir(repoPath)
	tool, ok := ToolCatalog[toolName]
	if !ok {
		return ""
	}

	binaryName := tool.BinaryName + platform.BinaryExt()
	return filepath.Join(binDir, binaryName)
}

func VerifyCache(repoPath string, lock *config.TinkitLock, platform Platform) error {
	if lock == nil {
		return nil
	}

	binDir := GetBinDir(repoPath)

	for toolName, entry := range lock.Tools {
		if entry.BinaryVersion == "" || entry.BinaryVersion == "null" {
			continue
		}

		tool, ok := ToolCatalog[toolName]
		if !ok {
			continue
		}

		binaryName := tool.BinaryName + platform.BinaryExt()
		binaryPath := filepath.Join(binDir, binaryName)

		if _, err := os.Stat(binaryPath); err != nil {
			return fmt.Errorf("tool %s not found at %s (expected version %s): run 'tinkit init' to install",
				toolName, binaryPath, entry.BinaryVersion)
		}

		if tool.LatestVersion != entry.BinaryVersion {
			return fmt.Errorf("tool %s version mismatch: installed %s, lockfile expects %s: run 'tinkit --upgrade' or 'tinkit init'",
				toolName, tool.LatestVersion, entry.BinaryVersion)
		}
	}

	return nil
}

func EnsureBinDir(repoPath string) error {
	binDir := GetBinDir(repoPath)
	return os.MkdirAll(binDir, 0755)
}
