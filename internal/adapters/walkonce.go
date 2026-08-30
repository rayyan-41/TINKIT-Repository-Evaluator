package adapters

import (
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

// walkedFile is one file produced by the shared tree walk. Both
// extractEndpoints and extractDBSchemas previously ran their own
// filepath.Walk with identical exclusion logic, which meant a large
// repository was traversed twice to answer questions about overlapping
// sets of files. This struct carries everything either extractor needs
// so the walk happens once.
type walkedFile struct {
	// AbsPath is the absolute path on disk, for os.Open.
	AbsPath string
	// RelPath is the repo-relative, forward-slash path, for output.
	RelPath string
	// Ext is the lowercased file extension (e.g. ".py").
	Ext string
}

// walkRepo walks the repository once, applying the shared exclusion logic
// that both extractEndpoints and extractDBSchemas used independently. It
// returns every non-excluded file whose extension appears in any of the
// given extension sets, in the order filepath.Walk visits them — which is
// the lexical order the two extractors previously relied on.
//
// The extension sets are keyed by category ("api", "db") so the walk can
// collect files for both in one pass. A file whose extension appears in
// either set is included.
func walkRepo(repoPath string, excluder *pathfilter.Excluder, extSets ...map[string]bool) ([]walkedFile, error) {
	// Merge all extension sets into one lookup so the walk visits each
	// file at most once, regardless of how many categories claim it.
	merged := make(map[string]bool)
	for _, set := range extSets {
		for ext := range set {
			merged[ext] = true
		}
	}

	var files []walkedFile

	err := filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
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

		ext := filepath.Ext(path)
		if !merged[ext] {
			return nil
		}

		files = append(files, walkedFile{
			AbsPath: path,
			RelPath: rel,
			Ext:     ext,
		})
		return nil
	})

	return files, err
}
