package tools

import (
	"strings"
	"testing"
)

func TestGetTool(t *testing.T) {
	tool, ok := GetTool("ripgrep")
	if !ok {
		t.Fatal("expected ripgrep to be in catalog")
	}
	if tool.Name != "ripgrep" {
		t.Errorf("expected ripgrep, got %q", tool.Name)
	}
	if tool.LatestVersion == "" {
		t.Error("expected version to be set")
	}
	if tool.License == "" {
		t.Error("expected license to be set")
	}
}

func TestGetTool_NotFound(t *testing.T) {
	_, ok := GetTool("nonexistent")
	if ok {
		t.Error("expected false for nonexistent tool")
	}
}

func TestGetRequiredTools(t *testing.T) {
	tools := GetRequiredTools()
	if len(tools) == 0 {
		t.Fatal("expected at least one required tool")
	}

	for _, name := range tools {
		if name == "codeql" {
			t.Error("codeql should not be in required tools")
		}
	}

	// Order must be stable: it drives init's output and the lockfile.
	for i := 1; i < len(tools); i++ {
		if tools[i-1] > tools[i] {
			t.Fatalf("required tools are not sorted: %v", tools)
		}
	}
}

// The old catalog built one URL from {os}/{arch} templates, which matched no
// real release-asset naming scheme and 404'd for nine of ten tools. These
// assertions pin the shapes that were verified against the live releases.
func TestAssetURL_MatchesPublishedAssetNames(t *testing.T) {
	cases := []struct {
		tool     string
		platform Platform
		want     string
	}{
		{"ripgrep", Platform{"linux", "amd64"},
			"https://github.com/BurntSushi/ripgrep/releases/download/15.2.0/ripgrep-15.2.0-x86_64-unknown-linux-musl.tar.gz"},
		{"ripgrep", Platform{"windows", "amd64"},
			"https://github.com/BurntSushi/ripgrep/releases/download/15.2.0/ripgrep-15.2.0-x86_64-pc-windows-msvc.zip"},
		{"trufflehog", Platform{"linux", "amd64"},
			"https://github.com/trufflesecurity/trufflehog/releases/download/v3.97.0/trufflehog_3.97.0_linux_amd64.tar.gz"},
		// osv-scanner v2 omits the version from the asset filename.
		{"osv-scanner", Platform{"linux", "amd64"},
			"https://github.com/google/osv-scanner/releases/download/v2.5.1/osv-scanner_linux_amd64"},
		{"tree-sitter", Platform{"darwin", "arm64"},
			"https://github.com/tree-sitter/tree-sitter/releases/download/v0.26.12/tree-sitter-macos-arm64.gz"},
		{"checkov", Platform{"linux", "amd64"},
			"https://github.com/bridgecrewio/checkov/releases/download/3.3.9/checkov_linux_X86_64.zip"},
	}

	for _, c := range cases {
		tool, ok := GetTool(c.tool)
		if !ok {
			t.Fatalf("%s missing from catalog", c.tool)
		}
		asset, ok := tool.AssetFor(c.platform)
		if !ok {
			t.Fatalf("%s has no asset for %s", c.tool, c.platform)
		}
		if got := AssetURL(tool, asset); got != c.want {
			t.Errorf("%s/%s:\n got  %s\n want %s", c.tool, c.platform, got, c.want)
		}
	}
}

// Archive member paths were confirmed by listing the real archives; a wrong
// path means extraction fails at install time.
func TestArchiveMember_MatchesArchiveLayout(t *testing.T) {
	rg, _ := GetTool("ripgrep")
	asset, _ := rg.AssetFor(Platform{"linux", "amd64"})
	if got := ArchiveMember(rg, asset); got != "ripgrep-15.2.0-x86_64-unknown-linux-musl/rg" {
		t.Errorf("ripgrep member path: %q", got)
	}

	asset, _ = rg.AssetFor(Platform{"windows", "amd64"})
	if got := ArchiveMember(rg, asset); got != "ripgrep-15.2.0-x86_64-pc-windows-msvc/rg.exe" {
		t.Errorf("ripgrep windows member path: %q", got)
	}

	th, _ := GetTool("trufflehog")
	asset, _ = th.AssetFor(Platform{"linux", "amd64"})
	if got := ArchiveMember(th, asset); got != "trufflehog" {
		t.Errorf("trufflehog member path: %q", got)
	}
}

// semgrep and repomix publish no release binaries at all. Declaring that is
// what lets init tell the user to install them rather than 404ing on a URL
// that never existed.
func TestExternallyInstalledToolsAreDeclared(t *testing.T) {
	for _, name := range []string{"semgrep", "repomix", "joern", "codeql"} {
		tool, ok := GetTool(name)
		if !ok {
			t.Fatalf("%s missing from catalog", name)
		}
		if tool.Downloadable() {
			t.Errorf("%s is marked downloadable but has no verified release binary", name)
		}
		if tool.ExternalInstall == "" {
			t.Errorf("%s must carry install instructions", name)
		}
	}
}

func TestDownloadableToolsHaveCompleteAssets(t *testing.T) {
	for name, tool := range ToolCatalog {
		if !tool.Downloadable() {
			continue
		}
		if tool.Repo == "" || tool.TagTemplate == "" || tool.BinaryName == "" {
			t.Errorf("%s is downloadable but missing repo/tag/binary name", name)
		}
		for platform, asset := range tool.Assets {
			if asset.File == "" {
				t.Errorf("%s/%s has no asset filename", name, platform)
			}
			if asset.Archive == ArchiveTarGz || asset.Archive == ArchiveZip {
				if asset.PathInArchive == "" {
					t.Errorf("%s/%s is a %s archive but names no member path", name, platform, asset.Archive)
				}
			}
			if asset.Checksum != "" && asset.ChecksumKind == ChecksumNone {
				t.Errorf("%s/%s declares a checksum file but no format", name, platform)
			}
		}
	}
}

func TestCodeQLRequiresLicense(t *testing.T) {
	tool, ok := GetTool("codeql")
	if !ok {
		t.Fatal("expected codeql to be in catalog")
	}
	if !tool.RequiresLicense {
		t.Error("expected codeql to require license")
	}
	if tool.LicenseWarning == "" {
		t.Error("expected license warning")
	}
	if !strings.Contains(tool.LicenseWarning, "GHAS") {
		t.Error("license warning should name the GHAS requirement")
	}
}
