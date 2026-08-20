package tools

import (
	"fmt"
	"sort"
	"strings"
)

// ChecksumKind is the format of a published checksum file.
type ChecksumKind string

const (
	ChecksumNone ChecksumKind = ""
	// ChecksumSingle: the file holds one hash, optionally followed by a filename.
	ChecksumSingle ChecksumKind = "single"
	// ChecksumList: "hash  filename" lines covering every asset in the release.
	ChecksumList ChecksumKind = "list"
)

// Asset is one downloadable artifact for one platform.
//
// The previous catalog modelled every tool with a single URL template built
// from {os} and {arch}. Real release assets do not share a naming scheme --
// ripgrep uses Rust target triples, checkov uses X86_64, tree-sitter uses x64,
// osv-scanner v2 omits the version entirely -- so that template produced a 404
// for nine of the ten tools. Assets are therefore enumerated per platform.
type Asset struct {
	// File is the release asset filename; {version} is substituted.
	File string
	// Archive is how the asset is packaged.
	Archive ArchiveKind
	// PathInArchive locates the executable inside a tar/zip. Empty means the
	// archive wraps a single executable.
	PathInArchive string
	// Checksum is the checksum asset filename, empty when the project
	// publishes none. {version} is substituted.
	Checksum     string
	ChecksumKind ChecksumKind
}

type ToolInfo struct {
	Name        string
	Description string
	// Repo is the GitHub "owner/name" hosting the releases.
	Repo string
	// TagTemplate builds the release tag; {version} is substituted.
	TagTemplate string
	// LatestVersion is the pinned version. Design doc §6/§9: versions change
	// only through an explicit init or --upgrade, never implicitly.
	LatestVersion string
	BinaryName    string
	License       string

	RequiresLicense bool
	LicenseWarning  string

	// ExternalInstall is set for tools that publish no downloadable release
	// binary. Naming them honestly lets `tinkit init` report what the user must
	// install themselves instead of emitting a 404 for a URL that never existed.
	ExternalInstall string

	// Assets is keyed by "os/arch" (see Platform.String).
	Assets map[string]Asset
}

// Downloadable reports whether Tinkit publishes any fetchable asset for this
// tool at all. Per-platform availability is a separate question -- answer it
// with AssetFor, since a tool can ship a binary on one platform and require a
// package manager on another (universal-ctags is Windows-only here).
func (t ToolInfo) Downloadable() bool { return len(t.Assets) > 0 }

// DownloadableOn reports whether Tinkit can fetch this tool for a platform.
func (t ToolInfo) DownloadableOn(p Platform) bool {
	_, ok := t.AssetFor(p)
	return ok
}

// AssetFor returns the asset for a platform, if the tool ships one.
func (t ToolInfo) AssetFor(p Platform) (Asset, bool) {
	a, ok := t.Assets[p.String()]
	return a, ok
}

// Tag renders the release tag for the pinned version.
func (t ToolInfo) Tag() string {
	return strings.ReplaceAll(t.TagTemplate, "{version}", t.LatestVersion)
}

// All asset names and paths below were verified against the GitHub releases API
// and confirmed to return HTTP 200 before being written here.
var ToolCatalog = map[string]ToolInfo{
	"ripgrep": {
		Name:          "ripgrep",
		Description:   "Fast recursive grep",
		Repo:          "BurntSushi/ripgrep",
		TagTemplate:   "{version}",
		LatestVersion: "15.2.0",
		BinaryName:    "rg",
		License:       "MIT/Unlicense",
		Assets: map[string]Asset{
			"linux/amd64":   rgAsset("x86_64-unknown-linux-musl", "tar.gz", "rg"),
			"linux/arm64":   rgAsset("aarch64-unknown-linux-gnu", "tar.gz", "rg"),
			"darwin/amd64":  rgAsset("x86_64-apple-darwin", "tar.gz", "rg"),
			"darwin/arm64":  rgAsset("aarch64-apple-darwin", "tar.gz", "rg"),
			"windows/amd64": rgAsset("x86_64-pc-windows-msvc", "zip", "rg.exe"),
			"windows/arm64": rgAsset("aarch64-pc-windows-msvc", "zip", "rg.exe"),
		},
	},

	"trufflehog": {
		Name:          "trufflehog",
		Description:   "Secret scanning",
		Repo:          "trufflesecurity/trufflehog",
		TagTemplate:   "v{version}",
		LatestVersion: "3.97.0",
		BinaryName:    "trufflehog",
		License:       "AGPL-3.0",
		Assets: map[string]Asset{
			"linux/amd64":   thAsset("linux_amd64", "trufflehog"),
			"linux/arm64":   thAsset("linux_arm64", "trufflehog"),
			"darwin/amd64":  thAsset("darwin_amd64", "trufflehog"),
			"darwin/arm64":  thAsset("darwin_arm64", "trufflehog"),
			"windows/amd64": thAsset("windows_amd64", "trufflehog.exe"),
			"windows/arm64": thAsset("windows_arm64", "trufflehog.exe"),
		},
	},

	"osv-scanner": {
		Name:          "osv-scanner",
		Description:   "Dependency vulnerability scanning",
		Repo:          "google/osv-scanner",
		TagTemplate:   "v{version}",
		LatestVersion: "2.5.1",
		BinaryName:    "osv-scanner",
		License:       "Apache-2.0",
		Assets: map[string]Asset{
			// v2 assets carry no version in the filename.
			"linux/amd64":   osvAsset("osv-scanner_linux_amd64"),
			"linux/arm64":   osvAsset("osv-scanner_linux_arm64"),
			"darwin/amd64":  osvAsset("osv-scanner_darwin_amd64"),
			"darwin/arm64":  osvAsset("osv-scanner_darwin_arm64"),
			"windows/amd64": osvAsset("osv-scanner_windows_amd64.exe"),
			"windows/arm64": osvAsset("osv-scanner_windows_arm64.exe"),
		},
	},

	"tree-sitter": {
		Name:          "tree-sitter",
		Description:   "AST parsing framework",
		Repo:          "tree-sitter/tree-sitter",
		TagTemplate:   "v{version}",
		LatestVersion: "0.26.12",
		BinaryName:    "tree-sitter",
		License:       "MIT",
		Assets: map[string]Asset{
			// Single-stream gzip, not a tar: the decompressed stream is the binary.
			"linux/amd64":   {File: "tree-sitter-linux-x64.gz", Archive: ArchiveGz},
			"linux/arm64":   {File: "tree-sitter-linux-arm64.gz", Archive: ArchiveGz},
			"darwin/amd64":  {File: "tree-sitter-macos-x64.gz", Archive: ArchiveGz},
			"darwin/arm64":  {File: "tree-sitter-macos-arm64.gz", Archive: ArchiveGz},
			"windows/amd64": {File: "tree-sitter-windows-x64.gz", Archive: ArchiveGz},
			"windows/arm64": {File: "tree-sitter-windows-arm64.gz", Archive: ArchiveGz},
		},
	},

	"checkov": {
		Name:          "checkov",
		Description:   "Infrastructure as Code scanning",
		Repo:          "bridgecrewio/checkov",
		TagTemplate:   "{version}",
		LatestVersion: "3.3.9",
		BinaryName:    "checkov",
		License:       "Apache-2.0",
		Assets: map[string]Asset{
			// No darwin/arm64 or windows/arm64 build is published.
			"linux/amd64":   {File: "checkov_linux_X86_64.zip", Archive: ArchiveZip, PathInArchive: "dist/checkov"},
			"linux/arm64":   {File: "checkov_linux_arm64.zip", Archive: ArchiveZip, PathInArchive: "dist/checkov"},
			"darwin/amd64":  {File: "checkov_darwin_X86_64.zip", Archive: ArchiveZip, PathInArchive: "dist/checkov"},
			"windows/amd64": {File: "checkov_windows_X86_64.zip", Archive: ArchiveZip, PathInArchive: "dist/checkov.exe"},
		},
	},

	"joern": {
		Name:          "joern",
		Description:   "Code analysis platform",
		Repo:          "joernio/joern",
		TagTemplate:   "v{version}",
		LatestVersion: "4.0.606",
		BinaryName:    "joern",
		License:       "Apache-2.0",
		// Joern ships a JVM application directory rather than a single
		// executable, and publishes SHA-512 rather than SHA-256 checksums.
		// Unpacking it correctly needs work beyond a single-binary extract, so
		// it is declared external rather than half-supported.
		ExternalInstall: "Download joern-cli from https://github.com/joernio/joern/releases and put the joern launcher on PATH.",
	},

	// opengrep is the SAST and call-graph engine Tinkit installs. It is the
	// maintained open-source fork of Semgrep's OSS engine and takes the same
	// command line and emits the same JSON, so the adapters are unchanged.
	//
	// Semgrep itself stays in the catalog as an alternate, but it cannot be the
	// default: it publishes zero release binaries (verified against the
	// releases API) and does not run on Windows at all -- it requires WSL. Two
	// of Tinkit's eight categories depended on a tool a Windows user could not
	// install and a Linux user could only get through pip, which is exactly the
	// dependency section 1 sets out to avoid. opengrep publishes a standalone
	// executable for every platform Tinkit targets.
	"opengrep": {
		Name:          "opengrep",
		Description:   "Static analysis (SAST) and call-graph extraction",
		Repo:          "opengrep/opengrep",
		TagTemplate:   "v{version}",
		LatestVersion: "1.27.1",
		BinaryName:    "opengrep",
		License:       "LGPL-2.1",
		// The release publishes sigstore .cert/.sig pairs rather than a
		// checksum file, so there is no checksum asset to verify against.
		Assets: map[string]Asset{
			"linux/amd64":   {File: "opengrep_manylinux_x86", Archive: ArchiveNone},
			"linux/arm64":   {File: "opengrep_manylinux_aarch64", Archive: ArchiveNone},
			"darwin/amd64":  {File: "opengrep_osx_x86", Archive: ArchiveNone},
			"darwin/arm64":  {File: "opengrep_osx_arm64", Archive: ArchiveNone},
			"windows/amd64": {File: "opengrep_windows_x86.exe", Archive: ArchiveNone},
		},
	},

	"semgrep": {
		Name:          "semgrep",
		Description:   "Static analysis (SAST), alternate to opengrep",
		LatestVersion: "1.173.0",
		BinaryName:    "semgrep",
		License:       "LGPL-2.1",
		// Verified against the releases API: semgrep publishes zero release
		// assets. It is distributed through pip, Homebrew and Docker only, and
		// has no native Windows build. Used only if the user has installed it
		// and opengrep is absent.
		ExternalInstall: "Optional. opengrep is installed instead; to use semgrep, `pip install semgrep` (macOS/Linux only).",
	},

	"repomix": {
		Name:          "repomix",
		Description:   "Repository ingestion",
		LatestVersion: "0.2.29",
		BinaryName:    "repomix",
		License:       "MIT",
		// npm package; no binary releases are published.
		ExternalInstall: "Install with `npm install -g repomix`.",
	},

	"universal-ctags": {
		Name:          "universal-ctags",
		Description:   "Source code indexing",
		Repo:          "universal-ctags/ctags-win32",
		TagTemplate:   "v{version}",
		LatestVersion: "6.1.0",
		BinaryName:    "ctags",
		License:       "GPL-2.0",
		Assets: map[string]Asset{
			// ctags-win32 is, as the name says, Windows-only. On Linux and macOS
			// ctags comes from the system package manager.
			"windows/amd64": {File: "ctags-v{version}-x64.zip", Archive: ArchiveZip, PathInArchive: "ctags.exe"},
		},
		ExternalInstall: "On Linux/macOS install universal-ctags from your package manager (apt install universal-ctags, brew install universal-ctags).",
	},

	"codeql": {
		Name:            "codeql",
		Description:     "Semantic code analysis engine",
		Repo:            "github/codeql-action",
		TagTemplate:     "codeql-bundle-v{version}",
		LatestVersion:   "2.19.3",
		BinaryName:      "codeql",
		License:         "GHAS (proprietary binary)",
		RequiresLicense: true,
		LicenseWarning:  "CodeQL engine binary requires a GitHub Advanced Security (GHAS) license for use on private repositories. Free for public repos on github.com.",
		// The CodeQL bundle is a multi-gigabyte tree of engine plus query packs,
		// not a single binary; it needs a full tree extraction rather than the
		// single-binary path here.
		ExternalInstall: "Download the CodeQL bundle from https://github.com/github/codeql-action/releases and put the codeql launcher on PATH.",
	},
}

func rgAsset(triple, archive, member string) Asset {
	ext := ".tar.gz"
	kind := ArchiveTarGz
	if archive == "zip" {
		ext = ".zip"
		kind = ArchiveZip
	}
	file := "ripgrep-{version}-" + triple + ext
	return Asset{
		File:          file,
		Archive:       kind,
		PathInArchive: "ripgrep-{version}-" + triple + "/" + member,
		Checksum:      file + ".sha256",
		ChecksumKind:  ChecksumSingle,
	}
}

func thAsset(platform, member string) Asset {
	return Asset{
		File:          "trufflehog_{version}_" + platform + ".tar.gz",
		Archive:       ArchiveTarGz,
		PathInArchive: member,
		Checksum:      "trufflehog_{version}_checksums.txt",
		ChecksumKind:  ChecksumList,
	}
}

func osvAsset(file string) Asset {
	return Asset{
		File:         file,
		Archive:      ArchiveNone,
		Checksum:     "osv-scanner_SHA256SUMS",
		ChecksumKind: ChecksumList,
	}
}

func GetTool(name string) (ToolInfo, bool) {
	tool, ok := ToolCatalog[name]
	return tool, ok
}

// GetRequiredTools lists the non-opt-in tools, in a stable order so that init
// output and lockfile contents are deterministic.
func GetRequiredTools() []string {
	names := make([]string, 0, len(ToolCatalog))
	for name := range ToolCatalog {
		if name != "codeql" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// AssetURL builds the download URL for one asset.
func AssetURL(tool ToolInfo, asset Asset) string {
	return releaseURL(tool, asset.File)
}

// ChecksumURL builds the URL of the checksum file covering an asset, or "" if
// the project publishes none.
func ChecksumURL(tool ToolInfo, asset Asset) string {
	if asset.Checksum == "" {
		return ""
	}
	return releaseURL(tool, asset.Checksum)
}

// releaseBaseURL is a variable so tests can point the catalog at a local
// server. Production always uses github.com.
var releaseBaseURL = "https://github.com"

func releaseURL(tool ToolInfo, file string) string {
	return fmt.Sprintf("%s/%s/releases/download/%s/%s",
		releaseBaseURL, tool.Repo, tool.Tag(), subst(file, tool.LatestVersion))
}

// AssetFile is the rendered asset filename, used to look an entry up inside a
// list-format checksum file.
func AssetFile(tool ToolInfo, asset Asset) string {
	return subst(asset.File, tool.LatestVersion)
}

// ArchiveMember is the rendered path of the executable inside the archive.
func ArchiveMember(tool ToolInfo, asset Asset) string {
	return subst(asset.PathInArchive, tool.LatestVersion)
}

func subst(s, version string) string {
	return strings.ReplaceAll(s, "{version}", version)
}

// InstallHint returns the human-readable installation instructions for a tool
// that Tinkit cannot install itself, or a pointer at `tinkit init` for one it
// can. Adapters use it so a missing tool explains itself at the point of use
// rather than only during init.
func InstallHint(name string) string {
	tool, ok := ToolCatalog[name]
	if !ok {
		return ""
	}
	if tool.ExternalInstall != "" {
		return tool.ExternalInstall
	}
	return "run `tinkit init` to install it"
}
