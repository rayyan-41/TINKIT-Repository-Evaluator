package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func DownloadTool(tool ToolInfo, platform Platform, destDir string) error {
	url := GetDownloadURL(tool, platform)

	tmpFile := filepath.Join(destDir, tool.BinaryName+".tmp")
	if err := downloadFile(url, tmpFile); err != nil {
		return fmt.Errorf("downloading %s: %w", tool.Name, err)
	}

	checksumURL := tool.ChecksumURL
	if checksumURL != "" {
		checksumURL = replaceTemplate(checksumURL, "{version}", tool.LatestVersion)
		osName, archName := platform.Normalized()
		checksumURL = replaceTemplate(checksumURL, "{os}", osName)
		checksumURL = replaceTemplate(checksumURL, "{arch}", archName)

		expectedHash, err := downloadChecksum(checksumURL)
		if err == nil {
			if err := verifyChecksum(tmpFile, expectedHash); err != nil {
				os.Remove(tmpFile)
				return fmt.Errorf("checksum verification failed for %s: %w", tool.Name, err)
			}
		}
	}

	binaryName := tool.BinaryName + platform.BinaryExt()
	destPath := filepath.Join(destDir, binaryName)

	if err := os.Rename(tmpFile, destPath); err != nil {
		return fmt.Errorf("moving binary: %w", err)
	}

	if platform.OS != "windows" {
		if err := os.Chmod(destPath, 0755); err != nil {
			return fmt.Errorf("setting permissions: %w", err)
		}
	}

	return nil
}

func downloadFile(url, destPath string) error {
	resp, err := http.Get(url)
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

func downloadChecksum(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	parts := strings.Fields(string(data))
	if len(parts) > 0 {
		return parts[0], nil
	}

	return "", fmt.Errorf("empty checksum file")
}

func verifyChecksum(filePath, expectedHash string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if actualHash != expectedHash {
		return fmt.Errorf("expected %s, got %s", expectedHash, actualHash)
	}

	return nil
}
