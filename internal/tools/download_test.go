package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

	err := downloadFile(server.URL, dest)
	if err == nil {
		t.Error("expected error for 404")
	}
}

func TestVerifyChecksum_Valid(t *testing.T) {
	content := "test content"
	hash := sha256.Sum256([]byte(content))
	expectedHash := hex.EncodeToString(hash[:])

	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	os.WriteFile(filePath, []byte(content), 0644)

	if err := verifyChecksum(filePath, expectedHash); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyChecksum_Invalid(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	os.WriteFile(filePath, []byte("test content"), 0644)

	err := verifyChecksum(filePath, "invalidhash")
	if err == nil {
		t.Error("expected error for invalid checksum")
	}
}

func TestDownloadTool_MockServer(t *testing.T) {
	content := []byte("fake binary content")
	hash := sha256.Sum256(content)
	hashStr := hex.EncodeToString(hash[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/checksum" {
			w.Write([]byte(hashStr + "  binary"))
		} else {
			w.Write(content)
		}
	}))
	defer server.Close()

	tool := ToolInfo{
		Name:          "test-tool",
		LatestVersion: "1.0.0",
		DownloadURL:   server.URL + "/binary",
		ChecksumURL:   server.URL + "/checksum",
		BinaryName:    "test-tool",
		IsArchive:     false,
	}

	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	if err := DownloadTool(tool, platform, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	binaryPath := filepath.Join(dir, "test-tool")
	if _, err := os.Stat(binaryPath); err != nil {
		t.Error("expected binary to exist")
	}
}
