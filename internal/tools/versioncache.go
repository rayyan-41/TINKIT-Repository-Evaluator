package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// versionCacheFile lives beside the binaries it describes.
const versionCacheFile = ".versions.json"

// versionCacheEntry records what a binary reported, keyed to the exact file
// that reported it.
type versionCacheEntry struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time_unix_nano"`
}

// versionCache avoids re-asking every tool its version on every scan.
//
// Section 9 requires that the binary described by tinkit.lock is the binary
// that runs, and the only way to know that is to ask the binary. But asking is
// expensive: checkov is a PyInstaller bundle that takes ~21 seconds just to
// print its version, and probing the full toolkit cost more than half a minute
// before a scan had done any work at all -- on every single run.
//
// The version a binary reports cannot change unless the file does, so the
// answer is cached against the file's size and modification time. A swapped or
// upgraded binary differs in at least one of those and is re-probed; an
// untouched one is trusted. init and upgrade write the binaries and so
// invalidate the cache by construction.
type versionCache struct {
	path    string
	entries map[string]versionCacheEntry
	dirty   bool
}

func loadVersionCache(binDir string) *versionCache {
	c := &versionCache{
		path:    filepath.Join(binDir, versionCacheFile),
		entries: map[string]versionCacheEntry{},
	}
	data, err := os.ReadFile(c.path)
	if err != nil {
		return c
	}
	// A corrupt cache is not an error: it just means every tool is re-probed.
	_ = json.Unmarshal(data, &c.entries)
	return c
}

// lookup returns the cached version for a binary whose stat still matches.
func (c *versionCache) lookup(binaryPath string, info os.FileInfo) (string, bool) {
	entry, ok := c.entries[filepath.Base(binaryPath)]
	if !ok {
		return "", false
	}
	if entry.Size != info.Size() || entry.ModTime != info.ModTime().UnixNano() {
		return "", false
	}
	return entry.Version, entry.Version != ""
}

func (c *versionCache) store(binaryPath string, info os.FileInfo, version string) {
	c.entries[filepath.Base(binaryPath)] = versionCacheEntry{
		Version: version,
		Size:    info.Size(),
		ModTime: info.ModTime().UnixNano(),
	}
	c.dirty = true
}

// save writes the cache back. Failure is ignored: the cache is an optimization,
// and a read-only tool directory should not fail a scan.
func (c *versionCache) save() {
	if !c.dirty {
		return
	}

	// Marshal from a sorted view so the file is byte-stable across runs.
	keys := make([]string, 0, len(c.entries))
	for k := range c.entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ordered := make(map[string]versionCacheEntry, len(keys))
	for _, k := range keys {
		ordered[k] = c.entries[k]
	}

	data, err := json.MarshalIndent(ordered, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(c.path, append(data, '\n'), 0o644)
}
