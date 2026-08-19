package tools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadFile_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "test.txt")

	if err := downloadFile(server.URL, dest); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading file: %v", err)
	}
	if string(data) != "test content" {
		t.Errorf("expected 'test content', got %q", string(data))
	}
}

func TestDownloadFile_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "test.txt")

	if err := downloadFile(server.URL, dest); err == nil {
		t.Error("expected error for 404")
	}
}

func TestVerifyChecksum_Valid(t *testing.T) {
	content := "test content"
	sum := sha256.Sum256([]byte(content))

	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	os.WriteFile(filePath, []byte(content), 0644)

	if err := verifyChecksum(filePath, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyChecksum_Invalid(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	os.WriteFile(filePath, []byte("test content"), 0644)

	if err := verifyChecksum(filePath, "invalidhash"); err == nil {
		t.Error("expected error for invalid checksum")
	}
}

// A release-wide checksum list must be matched by asset name. Taking the first
// line would verify the download against a different artifact's hash.
func TestHashFromList_MatchesByAssetName(t *testing.T) {
	body := strings.Join([]string{
		"aaaa  trufflehog_3.97.0_darwin_amd64.tar.gz",
		"bbbb  trufflehog_3.97.0_linux_amd64.tar.gz",
		"cccc *trufflehog_3.97.0_windows_amd64.tar.gz",
	}, "\n")

	got, err := hashFromList(body, "trufflehog_3.97.0_linux_amd64.tar.gz")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "bbbb" {
		t.Errorf("expected bbbb, got %q", got)
	}

	// The '*' binary-mode prefix must not defeat the match.
	got, err = hashFromList(body, "trufflehog_3.97.0_windows_amd64.tar.gz")
	if err != nil || got != "cccc" {
		t.Errorf("binary-mode prefix not handled: %q %v", got, err)
	}

	if _, err := hashFromList(body, "not_in_list.tar.gz"); err == nil {
		t.Error("expected an error when the asset has no checksum entry")
	}
}

func TestHashFromSingle(t *testing.T) {
	want := "71b2fef860abe467217a538ff31de02f5258807c0129f771846f87bd029aafc5"

	cases := map[string]string{
		"bare hash":       want + "\n",
		"hash + filename": want + "  ripgrep-15.2.0-x86_64-unknown-linux-musl.tar.gz\n",
		"binary mode":     want + " *ripgrep.tar.gz\n",
		// ripgrep publishes a CertUtil transcript rather than a bare hash.
		// Taking the first whitespace field made the banner word "SHA256" the
		// expected hash, so every ripgrep install failed verification -- caught
		// only once checksum failures stopped being silently ignored.
		"certutil transcript": "SHA256 hash of ripgrep-15.2.0-x86_64-pc-windows-msvc.zip:\r\n" +
			want + "\r\nCertUtil: -hashfile command completed successfully.\r\n",
	}

	for name, body := range cases {
		got, err := hashFromSingle(body)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
			continue
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	if _, err := hashFromSingle("   \n"); err == nil {
		t.Error("expected an error for an empty checksum file")
	}
	if _, err := hashFromSingle("no hashes here at all\n"); err == nil {
		t.Error("expected an error when no hash is present")
	}
}

// End-to-end through the real DownloadTool path: tar.gz asset, list-format
// checksum, member extracted out of the archive.
func TestDownloadTool_ExtractsFromTarGz(t *testing.T) {
	archive := makeTarGz(t, map[string]string{
		"pkg-1.0.0/README.md": "docs",
		"pkg-1.0.0/demo":      "#!/bin/sh\necho hi\n",
	})
	sum := sha256.Sum256(archive)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "checksums.txt"):
			w.Write([]byte(hex.EncodeToString(sum[:]) + "  demo-1.0.0.tar.gz\n"))
		default:
			w.Write(archive)
		}
	}))
	defer server.Close()

	restore := releaseBaseURL
	releaseBaseURL = server.URL
	defer func() { releaseBaseURL = restore }()

	tool := ToolInfo{
		Name:          "demo",
		Repo:          "acme/demo",
		TagTemplate:   "v{version}",
		LatestVersion: "1.0.0",
		BinaryName:    "demo",
		Assets: map[string]Asset{
			"linux/amd64": {
				File:          "demo-{version}.tar.gz",
				Archive:       ArchiveTarGz,
				PathInArchive: "pkg-{version}/demo",
				Checksum:      "checksums.txt",
				ChecksumKind:  ChecksumList,
			},
		},
	}

	dir := t.TempDir()
	if err := DownloadTool(tool, Platform{"linux", "amd64"}, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "demo"))
	if err != nil {
		t.Fatalf("expected the extracted binary: %v", err)
	}
	// Before this change the downloaded archive was renamed to the binary
	// name, so the installed "binary" was a gzip stream.
	if !strings.HasPrefix(string(got), "#!/bin/sh") {
		t.Errorf("archive was not extracted; got %q", string(got[:min(20, len(got))]))
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.download")); !os.IsNotExist(err) {
		t.Error("temporary download file was left behind")
	}
}

// A declared checksum is a hard gate. The previous implementation ignored a
// mismatch when the checksum *fetch* failed, so verification never ran.
func TestDownloadTool_ChecksumMismatchFails(t *testing.T) {
	archive := makeTarGz(t, map[string]string{"pkg-1.0.0/demo": "payload"})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "checksums.txt") {
			w.Write([]byte(strings.Repeat("0", 64) + "  demo-1.0.0.tar.gz\n"))
			return
		}
		w.Write(archive)
	}))
	defer server.Close()

	restore := releaseBaseURL
	releaseBaseURL = server.URL
	defer func() { releaseBaseURL = restore }()

	tool := ToolInfo{
		Name: "demo", Repo: "acme/demo", TagTemplate: "v{version}",
		LatestVersion: "1.0.0", BinaryName: "demo",
		Assets: map[string]Asset{"linux/amd64": {
			File: "demo-{version}.tar.gz", Archive: ArchiveTarGz,
			PathInArchive: "pkg-{version}/demo",
			Checksum:      "checksums.txt", ChecksumKind: ChecksumList,
		}},
	}

	dir := t.TempDir()
	err := DownloadTool(tool, Platform{"linux", "amd64"}, dir)
	if err == nil {
		t.Fatal("expected a checksum failure")
	}
	if !strings.Contains(err.Error(), "checksum") {
		t.Errorf("expected a checksum error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "demo")); statErr == nil {
		t.Error("a binary was installed despite a checksum mismatch")
	}
}

// An unreachable checksum file must fail the install rather than silently
// installing an unverified binary.
func TestDownloadTool_MissingChecksumFileFails(t *testing.T) {
	archive := makeTarGz(t, map[string]string{"pkg-1.0.0/demo": "payload"})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "checksums.txt") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write(archive)
	}))
	defer server.Close()

	restore := releaseBaseURL
	releaseBaseURL = server.URL
	defer func() { releaseBaseURL = restore }()

	tool := ToolInfo{
		Name: "demo", Repo: "acme/demo", TagTemplate: "v{version}",
		LatestVersion: "1.0.0", BinaryName: "demo",
		Assets: map[string]Asset{"linux/amd64": {
			File: "demo-{version}.tar.gz", Archive: ArchiveTarGz,
			PathInArchive: "pkg-{version}/demo",
			Checksum:      "checksums.txt", ChecksumKind: ChecksumList,
		}},
	}

	if err := DownloadTool(tool, Platform{"linux", "amd64"}, t.TempDir()); err == nil {
		t.Fatal("expected the install to fail when the checksum cannot be fetched")
	}
}

func TestDownloadTool_NotDownloadable(t *testing.T) {
	semgrep, _ := GetTool("semgrep")
	err := DownloadTool(semgrep, Platform{"linux", "amd64"}, t.TempDir())
	if err == nil {
		t.Fatal("expected an error for an externally installed tool")
	}
	var nd *ErrNotDownloadable
	if !asErr(err, &nd) {
		t.Fatalf("expected ErrNotDownloadable, got %T", err)
	}
	if !strings.Contains(nd.Instruction, "pip install semgrep") {
		t.Errorf("instruction should tell the user how to install it: %q", nd.Instruction)
	}
}

func TestDownloadTool_NoAssetForPlatform(t *testing.T) {
	checkov, _ := GetTool("checkov")
	// checkov publishes no darwin/arm64 build.
	err := DownloadTool(checkov, Platform{"darwin", "arm64"}, t.TempDir())
	if err == nil {
		t.Fatal("expected an error for an unpublished platform")
	}
	var na *ErrNoAssetForPlatform
	if !asErr(err, &na) {
		t.Fatalf("expected ErrNoAssetForPlatform, got %T", err)
	}
}

func makeTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)

	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	// Deterministic order.
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}

	for _, name := range names {
		body := files[name]
		hdr := &tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	zw.Close()
	return buf.Bytes()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// asErr is a tiny errors.As wrapper kept local so the table tests read cleanly.
func asErr(err error, target interface{}) bool {
	switch t := target.(type) {
	case **ErrNotDownloadable:
		var e *ErrNotDownloadable
		if errors.As(err, &e) {
			*t = e
			return true
		}
	case **ErrNoAssetForPlatform:
		var e *ErrNoAssetForPlatform
		if errors.As(err, &e) {
			*t = e
			return true
		}
	}
	return false
}
