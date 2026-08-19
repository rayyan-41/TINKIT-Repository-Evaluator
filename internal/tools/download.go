package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// httpClient bounds the parts of a fetch that can hang, without capping the
// transfer itself.
//
// A single overall Client.Timeout also covers reading the body, so a large
// asset on a slow link fails partway through even though it is progressing
// fine -- that is how a 34 MB trufflehog download died at the ten-minute mark.
// Connection, TLS and response-header stages are bounded instead, so a genuinely
// dead connection still fails fast.
var httpClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// ErrNotDownloadable is returned for tools Tinkit cannot fetch itself.
type ErrNotDownloadable struct {
	Tool        string
	Instruction string
}

func (e *ErrNotDownloadable) Error() string {
	return fmt.Sprintf("%s is not distributed as a downloadable release binary: %s", e.Tool, e.Instruction)
}

// ErrNoAssetForPlatform is returned when a tool publishes no build for the
// current OS/arch.
type ErrNoAssetForPlatform struct {
	Tool     string
	Platform Platform
}

func (e *ErrNoAssetForPlatform) Error() string {
	return fmt.Sprintf("%s publishes no build for %s", e.Tool, e.Platform)
}

// DownloadTool fetches a tool, verifies its published checksum, extracts the
// executable and installs it into destDir.
func DownloadTool(tool ToolInfo, platform Platform, destDir string) error {
	if !tool.Downloadable() {
		return &ErrNotDownloadable{Tool: tool.Name, Instruction: tool.ExternalInstall}
	}

	asset, ok := tool.AssetFor(platform)
	if !ok {
		if tool.ExternalInstall != "" {
			return &ErrNotDownloadable{Tool: tool.Name, Instruction: tool.ExternalInstall}
		}
		return &ErrNoAssetForPlatform{Tool: tool.Name, Platform: platform}
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("creating tool dir: %w", err)
	}

	tmpFile := filepath.Join(destDir, tool.BinaryName+".download")
	defer os.Remove(tmpFile)

	if err := downloadFile(AssetURL(tool, asset), tmpFile); err != nil {
		return fmt.Errorf("downloading %s: %w", tool.Name, err)
	}

	// Design doc §10 requires downloads be verified against published
	// checksums. The previous implementation treated a failed checksum *fetch*
	// as a pass, so verification silently did nothing; a declared checksum is
	// now a hard gate, and only genuinely unpublished ones are skipped.
	if url := ChecksumURL(tool, asset); url != "" {
		expected, err := fetchExpectedHash(url, asset.ChecksumKind, AssetFile(tool, asset))
		if err != nil {
			return fmt.Errorf("fetching checksum for %s: %w", tool.Name, err)
		}
		if err := verifyChecksum(tmpFile, expected); err != nil {
			return fmt.Errorf("checksum verification failed for %s: %w", tool.Name, err)
		}
	}

	destPath := filepath.Join(destDir, tool.BinaryName+platform.BinaryExt())
	if err := ExtractBinary(tmpFile, asset.Archive, ArchiveMember(tool, asset), destPath); err != nil {
		return fmt.Errorf("extracting %s: %w", tool.Name, err)
	}

	if platform.OS != "windows" {
		if err := os.Chmod(destPath, 0755); err != nil {
			return fmt.Errorf("setting permissions: %w", err)
		}
	}

	return nil
}

func downloadFile(url, destPath string) error {
	resp, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, resp.Body)
	return err
}

// fetchExpectedHash retrieves the expected SHA-256 for an asset.
//
// Two published formats are handled: a single-hash file accompanying one asset
// (ripgrep's .sha256), and a release-wide list of "hash  filename" lines
// (trufflehog's checksums.txt, osv-scanner's SHA256SUMS). For the list format
// the asset's own line must be present -- falling back to the first line would
// verify against the wrong artifact.
func fetchExpectedHash(url string, kind ChecksumKind, assetFile string) (string, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}

	switch kind {
	case ChecksumList:
		return hashFromList(string(data), assetFile)
	default:
		return hashFromSingle(string(data))
	}
}

// hashFromSingle finds the SHA-256 in a single-asset checksum file.
//
// The format is not standardised. A bare hash, "hash  filename", and
// ripgrep's CertUtil transcript --
//
//	SHA256 hash of ripgrep-15.2.0-x86_64-pc-windows-msvc.zip:
//	71b2fef8...
//	CertUtil: -hashfile command completed successfully.
//
// -- all occur in the wild, so the hash is located by shape rather than by
// position. Taking the first field turned that transcript's "SHA256" banner
// word into the expected hash.
func hashFromSingle(body string) (string, error) {
	for _, field := range strings.Fields(body) {
		candidate := strings.ToLower(strings.TrimPrefix(field, "*"))
		if isSHA256Hex(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no sha256 hash found in checksum file")
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

func hashFromList(body, assetFile string) (string, error) {
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// Some generators prefix the filename with '*' for binary mode.
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if filepath.Base(name) == assetFile {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum entry for %s", assetFile)
}

func verifyChecksum(filePath, expectedHash string) error {
	if expectedHash == "" {
		return fmt.Errorf("no expected hash")
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedHash) {
		return fmt.Errorf("expected %s, got %s", expectedHash, actual)
	}

	return nil
}
