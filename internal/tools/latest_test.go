package tools

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionFromTag(t *testing.T) {
	rg, _ := GetTool("ripgrep")
	if got := versionFromTag(rg, "15.2.0"); got != "15.2.0" {
		t.Errorf("bare tag: %q", got)
	}

	th, _ := GetTool("trufflehog")
	if got := versionFromTag(th, "v3.97.0"); got != "3.97.0" {
		t.Errorf("v-prefixed tag: %q", got)
	}

	ql, _ := GetTool("codeql")
	if got := versionFromTag(ql, "codeql-bundle-v2.19.3"); got != "2.19.3" {
		t.Errorf("codeql bundle tag: %q", got)
	}

	// A tag that does not fit the template must not be silently mangled.
	if got := versionFromTag(th, "nightly-build"); got != "" {
		t.Errorf("expected empty for a non-matching tag, got %q", got)
	}
}

// --upgrade must actually contact the upstream feed; the previous
// implementation compared against a compiled-in constant and never did.
func TestLatestReleaseVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/trufflesecurity/trufflehog/releases/latest" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"tag_name":"v4.0.1","draft":false,"prerelease":false}`))
	}))
	defer server.Close()

	restore := apiBaseURL
	apiBaseURL = server.URL
	defer func() { apiBaseURL = restore }()

	tool, _ := GetTool("trufflehog")
	got, err := LatestReleaseVersion(tool)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "4.0.1" {
		t.Errorf("expected 4.0.1, got %q", got)
	}
}

func TestLatestReleaseVersion_RejectsPrerelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v4.0.1-rc1","draft":false,"prerelease":true}`))
	}))
	defer server.Close()

	restore := apiBaseURL
	apiBaseURL = server.URL
	defer func() { apiBaseURL = restore }()

	tool, _ := GetTool("trufflehog")
	if _, err := LatestReleaseVersion(tool); err == nil {
		t.Error("expected a prerelease to be rejected as not stable")
	}
}

func TestLatestReleaseVersion_NoUpstreamFeed(t *testing.T) {
	semgrep, _ := GetTool("semgrep")
	if _, err := LatestReleaseVersion(semgrep); err == nil {
		t.Error("expected an error for a tool with no release feed")
	}
}
