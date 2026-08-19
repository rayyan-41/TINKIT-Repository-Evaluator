package tools

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// apiBaseURL is a variable so tests can point version discovery at a local
// server. Production always uses the GitHub API.
var apiBaseURL = "https://api.github.com"

// LatestReleaseVersion asks the upstream project what its newest stable
// release is.
//
// `tinkit --upgrade` previously compared the lockfile against the catalog
// constant compiled into the binary, so it could only ever "update" a lockfile
// to the version Tinkit was built with -- it never contacted the network and
// could not discover a genuinely newer release. Design doc §9 defines upgrade
// as fetching latest stable, and this is that fetch.
//
// Design doc §2.6 ("no silent updates") still holds: this is only ever called
// from an explicit --upgrade, never during check or scan.
func LatestReleaseVersion(tool ToolInfo) (string, error) {
	if tool.Repo == "" {
		return "", fmt.Errorf("%s has no upstream release feed", tool.Name)
	}

	url := fmt.Sprintf("%s/repos/%s/releases/latest", apiBaseURL, tool.Repo)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tinkit")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	var release struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return "", fmt.Errorf("parsing release feed: %w", err)
	}

	// §9 says "latest stable". /releases/latest already excludes drafts and
	// prereleases, but the flags are honoured in case that changes.
	if release.Draft || release.Prerelease {
		return "", fmt.Errorf("latest release of %s is not stable", tool.Name)
	}

	version := versionFromTag(tool, release.TagName)
	if version == "" {
		return "", fmt.Errorf("could not read a version out of tag %q", release.TagName)
	}
	return version, nil
}

// versionFromTag inverts TagTemplate, stripping whatever literal text
// surrounds {version} (a bare version, a "v" prefix, or CodeQL's
// "codeql-bundle-v" prefix).
func versionFromTag(tool ToolInfo, tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return ""
	}

	tmpl := tool.TagTemplate
	if tmpl == "" {
		return strings.TrimPrefix(tag, "v")
	}

	idx := strings.Index(tmpl, "{version}")
	if idx < 0 {
		return strings.TrimPrefix(tag, "v")
	}

	prefix := tmpl[:idx]
	suffix := tmpl[idx+len("{version}"):]

	if prefix != "" && !strings.HasPrefix(tag, prefix) {
		return ""
	}
	tag = strings.TrimPrefix(tag, prefix)

	if suffix != "" && !strings.HasSuffix(tag, suffix) {
		return ""
	}
	return strings.TrimSuffix(tag, suffix)
}
