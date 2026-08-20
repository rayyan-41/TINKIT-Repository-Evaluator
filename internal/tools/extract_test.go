package tools

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The archive layouts asserted here were confirmed by listing the real
// published archives for ripgrep, trufflehog, checkov and ctags-win32.
func TestExtractBinary_TarGzNestedMember(t *testing.T) {
	// ripgrep's layout: the binary sits under a versioned directory alongside
	// docs and shell completions, several of which are also plain files.
	archive := makeTarGz(t, map[string]string{
		"ripgrep-15.2.0-x86_64-unknown-linux-musl/COPYING":          "license text",
		"ripgrep-15.2.0-x86_64-unknown-linux-musl/README.md":        "readme",
		"ripgrep-15.2.0-x86_64-unknown-linux-musl/complete/rg.bash": "completions",
		"ripgrep-15.2.0-x86_64-unknown-linux-musl/rg":               "RGBINARY",
	})

	dir := t.TempDir()
	src := filepath.Join(dir, "rg.tar.gz")
	os.WriteFile(src, archive, 0644)

	dest := filepath.Join(dir, "bin", "rg")
	err := ExtractBinary(src, ArchiveTarGz, "ripgrep-15.2.0-x86_64-unknown-linux-musl/rg", dest)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading extracted binary: %v", err)
	}
	if string(got) != "RGBINARY" {
		t.Errorf("extracted the wrong member: %q", got)
	}
}

func TestExtractBinary_TarGzRootMember(t *testing.T) {
	// trufflehog's layout: binary at the archive root.
	archive := makeTarGz(t, map[string]string{
		"LICENSE":               "license",
		"docs/man/trufflehog.1": "man page",
		"trufflehog":            "THBINARY",
	})

	dir := t.TempDir()
	src := filepath.Join(dir, "th.tar.gz")
	os.WriteFile(src, archive, 0644)

	dest := filepath.Join(dir, "trufflehog")
	if err := ExtractBinary(src, ArchiveTarGz, "trufflehog", dest); err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, _ := os.ReadFile(dest)
	if string(got) != "THBINARY" {
		t.Errorf("extracted the wrong member: %q", got)
	}
}

func TestExtractBinary_ZipNestedMember(t *testing.T) {
	// checkov's layout: a single dist/checkov entry.
	archive := makeZip(t, map[string]string{
		"dist/checkov": "CHECKOVBINARY",
	})

	dir := t.TempDir()
	src := filepath.Join(dir, "checkov.zip")
	os.WriteFile(src, archive, 0644)

	dest := filepath.Join(dir, "checkov")
	if err := ExtractBinary(src, ArchiveZip, "dist/checkov", dest); err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, _ := os.ReadFile(dest)
	if string(got) != "CHECKOVBINARY" {
		t.Errorf("extracted the wrong member: %q", got)
	}
}

func TestExtractBinary_Gz(t *testing.T) {
	// tree-sitter ships a bare gzip stream rather than a tar.
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte("TSBINARY"))
	zw.Close()

	dir := t.TempDir()
	src := filepath.Join(dir, "tree-sitter.gz")
	os.WriteFile(src, buf.Bytes(), 0644)

	dest := filepath.Join(dir, "tree-sitter")
	if err := ExtractBinary(src, ArchiveGz, "", dest); err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, _ := os.ReadFile(dest)
	if string(got) != "TSBINARY" {
		t.Errorf("gz stream not decompressed: %q", got)
	}
}

func TestExtractBinary_NoArchiveMovesFile(t *testing.T) {
	// osv-scanner publishes a bare executable.
	dir := t.TempDir()
	src := filepath.Join(dir, "osv-scanner.download")
	os.WriteFile(src, []byte("OSVBINARY"), 0644)

	dest := filepath.Join(dir, "osv-scanner")
	if err := ExtractBinary(src, ArchiveNone, "", dest); err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, _ := os.ReadFile(dest)
	if string(got) != "OSVBINARY" {
		t.Errorf("file not moved into place: %q", got)
	}
}

func TestExtractBinary_MissingMemberIsAnError(t *testing.T) {
	archive := makeTarGz(t, map[string]string{"pkg/other": "x"})

	dir := t.TempDir()
	src := filepath.Join(dir, "a.tar.gz")
	os.WriteFile(src, archive, 0644)

	err := ExtractBinary(src, ArchiveTarGz, "pkg/missing", filepath.Join(dir, "out"))
	if err == nil {
		t.Fatal("expected an error when the named member is absent")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Errorf("error should name the member it looked for: %v", err)
	}
}

// Publishers vary in whether entries are prefixed with "./", and zip entries
// on some producers use backslashes.
func TestNormalizeEntry(t *testing.T) {
	cases := map[string]string{
		"./pkg/rg": "pkg/rg",
		"pkg/rg":   "pkg/rg",
		`pkg\rg`:   "pkg/rg",
		"pkg//rg":  "pkg/rg",
	}
	for in, want := range cases {
		if got := normalizeEntry(in); got != want {
			t.Errorf("normalizeEntry(%q) = %q, want %q", in, got, want)
		}
	}
}
