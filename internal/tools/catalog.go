package tools

type ToolInfo struct {
	Name            string
	Description     string
	LatestVersion   string
	DownloadURL     string
	ChecksumURL     string
	BinaryName      string
	IsArchive       bool
	ArchivePath     string
	License         string
	RequiresLicense bool
	LicenseWarning  string
}

var ToolCatalog = map[string]ToolInfo{
	"ripgrep": {
		Name:          "ripgrep",
		Description:   "Fast recursive grep",
		LatestVersion: "14.1.1",
		DownloadURL:   "https://github.com/BurntSushi/ripgrep/releases/download/{version}/ripgrep-{version}-{os}-{arch}.tar.gz",
		ChecksumURL:   "https://github.com/BurntSushi/ripgrep/releases/download/{version}/ripgrep-{version}-{os}-{arch}.tar.gz.sha256",
		BinaryName:    "rg",
		IsArchive:     true,
		ArchivePath:   "ripgrep-{version}-{os}-{arch}/rg",
		License:       "MIT/Unlicense",
	},
	"universal-ctags": {
		Name:          "universal-ctags",
		Description:   "Source code indexing",
		LatestVersion: "6.1.0",
		DownloadURL:   "https://github.com/universal-ctags/ctags-win32/releases/download/v{version}/ctags-{version}-{os}-{arch}.zip",
		BinaryName:    "ctags",
		IsArchive:     true,
		License:       "GPL-2.0",
	},
	"tree-sitter": {
		Name:          "tree-sitter",
		Description:   "AST parsing framework",
		LatestVersion: "0.24.3",
		DownloadURL:   "https://github.com/tree-sitter/tree-sitter/releases/download/v{version}/tree-sitter-{os}-{arch}.gz",
		BinaryName:    "tree-sitter",
		IsArchive:     false,
		License:       "MIT",
	},
	"semgrep": {
		Name:          "semgrep",
		Description:   "Static analysis (SAST)",
		LatestVersion: "1.95.0",
		DownloadURL:   "https://github.com/semgrep/semgrep/releases/download/v{version}/semgrep-{os}-{arch}.tar.gz",
		BinaryName:    "semgrep",
		IsArchive:     true,
		License:       "LGPL-2.1",
	},
	"joern": {
		Name:          "joern",
		Description:   "Code analysis platform",
		LatestVersion: "2.0.312",
		DownloadURL:   "https://github.com/joernio/joern/releases/download/v{version}/joern-cli-{os}-{arch}.zip",
		BinaryName:    "joern",
		IsArchive:     true,
		License:       "Apache-2.0",
	},
	"trufflehog": {
		Name:          "trufflehog",
		Description:   "Secret scanning",
		LatestVersion: "3.82.13",
		DownloadURL:   "https://github.com/trufflesecurity/trufflehog/releases/download/v{version}/trufflehog_{version}_{os}_{arch}.tar.gz",
		BinaryName:    "trufflehog",
		IsArchive:     true,
		License:       "AGPL-3.0",
	},
	"osv-scanner": {
		Name:          "osv-scanner",
		Description:   "Dependency vulnerability scanning",
		LatestVersion: "1.9.1",
		DownloadURL:   "https://github.com/google/osv-scanner/releases/download/v{version}/osv-scanner_{os}_{arch}",
		BinaryName:    "osv-scanner",
		IsArchive:     false,
		License:       "Apache-2.0",
	},
	"checkov": {
		Name:          "checkov",
		Description:   "Infrastructure as Code scanning",
		LatestVersion: "3.2.307",
		DownloadURL:   "https://github.com/bridgecrewio/checkov/releases/download/{version}/checkov-{os}-{arch}.tar.gz",
		BinaryName:    "checkov",
		IsArchive:     true,
		License:       "Apache-2.0",
	},
	"repomix": {
		Name:          "repomix",
		Description:   "Repository ingestion",
		LatestVersion: "0.2.29",
		DownloadURL:   "https://github.com/yamadashy/repomix/releases/download/v{version}/repomix-{os}-{arch}.tar.gz",
		BinaryName:    "repomix",
		IsArchive:     true,
		License:       "MIT",
	},
	"codeql": {
		Name:            "codeql",
		Description:     "Semantic code analysis engine",
		LatestVersion:   "2.19.3",
		DownloadURL:     "https://github.com/github/codeql-action/releases/download/codeql-bundle-v{version}/codeql-bundle-{os}-{arch}.tar.gz",
		BinaryName:      "codeql",
		IsArchive:       true,
		License:         "GHAS (proprietary binary)",
		RequiresLicense: true,
		LicenseWarning:  "CodeQL engine binary requires a GitHub Advanced Security (GHAS) license for use on private repositories. Free for public repos on github.com.",
	},
}

func GetTool(name string) (ToolInfo, bool) {
	tool, ok := ToolCatalog[name]
	return tool, ok
}

func GetRequiredTools() []string {
	var tools []string
	for name := range ToolCatalog {
		if name != "codeql" {
			tools = append(tools, name)
		}
	}
	return tools
}

func GetDownloadURL(tool ToolInfo, platform Platform) string {
	os, arch := platform.Normalized()
	url := tool.DownloadURL
	url = replaceTemplate(url, "{version}", tool.LatestVersion)
	url = replaceTemplate(url, "{os}", os)
	url = replaceTemplate(url, "{arch}", arch)
	return url
}

func GetArchivePath(tool ToolInfo, platform Platform) string {
	os, arch := platform.Normalized()
	path := tool.ArchivePath
	path = replaceTemplate(path, "{version}", tool.LatestVersion)
	path = replaceTemplate(path, "{os}", os)
	path = replaceTemplate(path, "{arch}", arch)
	return path
}

func replaceTemplate(s, old, new string) string {
	result := ""
	for i := 0; i < len(s); {
		if i+len(old) <= len(s) && s[i:i+len(old)] == old {
			result += new
			i += len(old)
		} else {
			result += string(s[i])
			i++
		}
	}
	return result
}
