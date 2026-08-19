package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLive_DownloadVerifyExtractRun exercises the whole install path against
// the real release feeds: fetch the asset, verify its published checksum,
// extract the executable, and run it.
//
// It is opt-in because it hits the network and pulls tens of megabytes. Set
// TINKIT_LIVE_TOOLS=1 to run it. The plan's Phase 5 asked for exactly this --
// "real tool integration tests gated behind a build tag" -- and its absence is
// why a catalog in which nine of ten URLs 404'd, and in which archives were
// never extracted, passed a green test suite.
func TestLive_DownloadVerifyExtractRun(t *testing.T) {
	if os.Getenv("TINKIT_LIVE_TOOLS") != "1" {
		t.Skip("set TINKIT_LIVE_TOOLS=1 to exercise real downloads")
	}

	platform := DetectPlatform()

	// ripgrep is the cheapest download in the catalog (~2 MB) and publishes a
	// per-asset checksum, so it covers fetch, verify, archive extraction and
	// execution end to end.
	for _, name := range []string{"ripgrep"} {
		t.Run(name, func(t *testing.T) {
			tool, ok := GetTool(name)
			if !ok {
				t.Fatalf("%s missing from catalog", name)
			}
			if _, ok := tool.AssetFor(platform); !ok {
				t.Skipf("%s publishes no build for %s", name, platform)
			}

			dir := t.TempDir()
			if err := DownloadTool(tool, platform, dir); err != nil {
				t.Fatalf("install failed: %v", err)
			}

			binary := filepath.Join(dir, tool.BinaryName+platform.BinaryExt())
			info, err := os.Stat(binary)
			if err != nil {
				t.Fatalf("expected an installed binary: %v", err)
			}
			if info.Size() == 0 {
				t.Fatal("installed binary is empty")
			}

			// The decisive assertion: before extraction existed, this file was
			// the downloaded archive renamed, and would not execute.
			out, err := exec.Command(binary, "--version").CombinedOutput()
			if err != nil {
				t.Fatalf("installed binary does not execute: %v\n%s", err, out)
			}

			version, ok := InstalledVersion(binary)
			if !ok {
				t.Fatalf("could not read a version from: %s", out)
			}
			if version != tool.LatestVersion {
				t.Errorf("installed %s, catalog pins %s", version, tool.LatestVersion)
			}
			if !strings.Contains(strings.ToLower(string(out)), tool.BinaryName) &&
				!strings.Contains(strings.ToLower(string(out)), tool.Name) {
				t.Errorf("unexpected version banner: %s", out)
			}
		})
	}
}
