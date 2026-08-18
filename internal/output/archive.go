package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func ArchiveRun(runsDir, timestamp string, runNumber int, sha string, latestDir string) error {
	dirName := fmt.Sprintf("%s_T%d_%s", timestamp, runNumber, sha)
	destDir := filepath.Join(runsDir, dirName)

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("creating run archive dir: %w", err)
	}

	return copyDir(latestDir, destDir)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		destPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(destPath, info.Mode())
		}

		return copyFile(path, destPath)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	return nil
}

func ParseRunDirName(dirName string) (timestamp string, runNumber int, sha string, err error) {
	parts := strings.SplitN(dirName, "_T", 2)
	if len(parts) != 2 {
		return "", 0, "", fmt.Errorf("invalid run dir name format: %s", dirName)
	}
	timestamp = parts[0]

	rest := parts[1]
	dashIdx := strings.Index(rest, "_")
	if dashIdx < 0 {
		return "", 0, "", fmt.Errorf("invalid run dir name format: %s", dirName)
	}

	n := 0
	for _, c := range rest[:dashIdx] {
		if c < '0' || c > '9' {
			return "", 0, "", fmt.Errorf("invalid run number in: %s", dirName)
		}
		n = n*10 + int(c-'0')
	}

	sha = rest[dashIdx+1:]
	return timestamp, n, sha, nil
}
