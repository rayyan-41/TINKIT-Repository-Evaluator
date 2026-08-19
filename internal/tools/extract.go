package tools

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ArchiveKind is how a downloaded asset is packaged.
type ArchiveKind string

const (
	ArchiveNone  ArchiveKind = ""
	ArchiveTarGz ArchiveKind = "tar.gz"
	ArchiveZip   ArchiveKind = "zip"
	ArchiveGz    ArchiveKind = "gz"
)

// maxExtractBytes caps how much a single archive member may expand to. Tool
// archives are tens of megabytes; anything wildly beyond that is a decompression
// bomb rather than a tool.
const maxExtractBytes = 1 << 31 // 2 GiB

// ExtractBinary pulls the executable out of a downloaded asset and writes it to
// destPath.
//
// Nothing here existed before: DownloadTool renamed the downloaded archive
// straight to the binary name, so `tinkit init` produced files like a 72 MB
// gzip stream called trufflehog.exe that could not execute. Eight of the ten
// catalogued tools ship as archives, so this was the difference between init
// installing tools and init installing nothing.
//
// memberPath selects the entry inside a tar or zip; it is ignored for the
// single-stream gz format. An empty memberPath means "the only executable-
// looking entry", which covers archives that wrap a single file.
func ExtractBinary(archivePath string, kind ArchiveKind, memberPath, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return fmt.Errorf("creating destination dir: %w", err)
	}

	switch kind {
	case ArchiveNone:
		return moveFile(archivePath, destPath)
	case ArchiveGz:
		return extractGz(archivePath, destPath)
	case ArchiveTarGz:
		return extractTarGz(archivePath, memberPath, destPath)
	case ArchiveZip:
		return extractZip(archivePath, memberPath, destPath)
	default:
		return fmt.Errorf("unsupported archive kind %q", kind)
	}
}

func extractGz(archivePath, destPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	zr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("opening gzip stream: %w", err)
	}
	defer zr.Close()

	return writeLimited(zr, destPath)
}

func extractTarGz(archivePath, memberPath, destPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	zr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("opening gzip stream: %w", err)
	}
	defer zr.Close()

	tr := tar.NewReader(zr)
	var candidate *tar.Header
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		if matchesMember(hdr.Name, memberPath) {
			return writeLimited(tr, destPath)
		}
		if memberPath == "" && looksExecutable(hdr.Name, hdr.Mode) {
			candidate = hdr
			// Keep reading only to confirm; the first executable wins.
			return writeLimited(tr, destPath)
		}
	}

	if candidate == nil {
		return fmt.Errorf("archive %s contains no entry matching %q", filepath.Base(archivePath), memberPath)
	}
	return nil
}

func extractZip(archivePath, memberPath, destPath string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("opening zip: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !matchesMember(f.Name, memberPath) {
			if memberPath != "" || !looksExecutable(f.Name, int64(f.Mode())) {
				continue
			}
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("opening %s in zip: %w", f.Name, err)
		}
		err = writeLimited(rc, destPath)
		rc.Close()
		return err
	}

	return fmt.Errorf("archive %s contains no entry matching %q", filepath.Base(archivePath), memberPath)
}

// matchesMember compares archive entry names by normalized path. Archives are
// always forward-slash regardless of the host, and some publishers prefix
// entries with "./".
func matchesMember(entry, memberPath string) bool {
	if memberPath == "" {
		return false
	}
	return normalizeEntry(entry) == normalizeEntry(memberPath)
}

func normalizeEntry(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return path.Clean(p)
}

func looksExecutable(name string, mode int64) bool {
	base := path.Base(normalizeEntry(name))
	if strings.HasSuffix(base, ".exe") {
		return true
	}
	if strings.Contains(base, ".") {
		return false
	}
	return mode&0111 != 0
}

func writeLimited(r io.Reader, destPath string) error {
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	n, err := io.Copy(out, io.LimitReader(r, maxExtractBytes))
	if err != nil {
		return fmt.Errorf("writing %s: %w", destPath, err)
	}
	if n == maxExtractBytes {
		return fmt.Errorf("refusing to extract %s: exceeds %d bytes", destPath, int64(maxExtractBytes))
	}
	return nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := writeLimited(in, dst); err != nil {
		return err
	}
	return os.Remove(src)
}
