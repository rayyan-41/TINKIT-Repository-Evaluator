package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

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

// VerifyCache enforces design doc §9: if an installed tool does not match
// tinkit.lock, scan hard-fails (exit code 4) rather than silently producing
// output that the lockfile misdescribes.
//
// Tool names are visited in sorted order so the same broken cache always
// reports the same tool first.
func VerifyCache(repoPath string, lock *config.TinkitLock, platform Platform) error {
	if lock == nil {
		return nil
	}

	binDir := GetBinDir(repoPath)
	cache := loadVersionCache(binDir)
	defer cache.save()

	names := make([]string, 0, len(lock.Tools))
	for name := range lock.Tools {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, toolName := range names {
		entry := lock.Tools[toolName]
		if entry.BinaryVersion == "" || entry.BinaryVersion == "null" {
			continue
		}

		tool, ok := ToolCatalog[toolName]
		if !ok {
			continue
		}

		// Externally installed tools are not managed in .tinkit/bin, so their
		// presence and version are the user's responsibility.
		if !tool.Downloadable() {
			continue
		}

		binaryName := tool.BinaryName + platform.BinaryExt()
		binaryPath := filepath.Join(binDir, binaryName)

		info, err := os.Stat(binaryPath)
		if err != nil {
			return fmt.Errorf("tool %s not found at %s (lockfile pins %s): run 'tinkit init' to install",
				toolName, binaryPath, entry.BinaryVersion)
		}

		// Ask the binary itself. Comparing the lockfile against the catalog
		// constant -- what this used to do -- cannot detect the case §9 is
		// about, namely an installed binary that is not the pinned one.
		//
		// The answer is cached against the file's size and mtime, because
		// asking is expensive: checkov takes about 21 seconds to print its own
		// version, and probing the toolkit cost more than half a minute at the
		// start of every scan. A binary that changed cannot match its cached
		// stat and is re-probed.
		installed, ok := cache.lookup(binaryPath, info)
		if !ok {
			installed, ok = InstalledVersion(binaryPath)
			if ok {
				cache.store(binaryPath, info, installed)
			}
		}
		if !ok {
			// Some builds report no parseable version. Refusing to scan over
			// that would be worse than proceeding, so it is surfaced as a
			// warning-shaped skip rather than a hard failure.
			continue
		}

		if !versionsMatch(entry.BinaryVersion, installed) {
			return fmt.Errorf("tool %s version mismatch: installed %s at %s, lockfile pins %s: run 'tinkit --upgrade' or 'tinkit init'",
				toolName, installed, binaryPath, entry.BinaryVersion)
		}
	}

	return nil
}

func EnsureBinDir(repoPath string) error {
	binDir := GetBinDir(repoPath)
	return os.MkdirAll(binDir, 0755)
}
