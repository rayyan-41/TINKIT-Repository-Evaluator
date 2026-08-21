package engine

import (
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

// walkRepo visits every file in a repository that analysis should consider,
// pruning excluded directories at the directory entry rather than by inspecting
// each file's parent.
//
// Every walker in the codebase previously wrote its own version of this, and
// each got the pruning subtly wrong in the same way: it called
// shouldSkipDir(filepath.Dir(path)) from a *file* callback and returned
// SkipDir. Returning SkipDir for a file skips the remainder of the containing
// directory, so whether a directory was pruned depended on which of its files
// the walk reached first. None of them consulted the user's exclude patterns
// either, so vendor/ and node_modules/ were classified, counted and searched
// no matter what the config said -- on a large repo that is the difference
// between seconds and minutes, and between a language breakdown describing the
// project and one describing its dependencies.
//
// visit receives the repo-relative path in forward-slash form alongside the
// host path.
func walkRepo(repoPath string, excluder *pathfilter.Excluder, visit func(rel, path string, info os.FileInfo) error) error {
	return filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// An unreadable entry is skipped, not fatal: a permission-denied
			// directory somewhere in a large tree should not fail the scan.
			return nil
		}

		rel, relErr := filepath.Rel(repoPath, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if info.IsDir() {
			if rel != "." && (pathfilter.SkipDir(path) || excluder.Matches(rel)) {
				return filepath.SkipDir
			}
			return nil
		}

		if excluder.Matches(rel) {
			return nil
		}
		return visit(rel, path, info)
	})
}

// repoExcluder builds the exclusion set for a repo walk from the configured
// patterns, always including Tinkit's own directories.
func repoExcluder(configured []string) *pathfilter.Excluder {
	return pathfilter.NewExcluder(pathfilter.EffectiveExcludes(configured))
}
