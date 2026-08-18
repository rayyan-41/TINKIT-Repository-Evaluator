package detector

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
)

type SignalEvaluator struct {
	repoPath string
	fileList []string
}

func NewSignalEvaluator(repoPath string) *SignalEvaluator {
	return &SignalEvaluator{repoPath: repoPath}
}

func (e *SignalEvaluator) EvaluateSignal(sig rules.Signal) (bool, string, error) {
	switch sig.Type {
	case "file_content_pattern":
		return e.evaluateFileContentPattern(sig.Pattern)
	case "file_exists":
		return e.evaluateFileExists(sig.Pattern)
	case "manifest_exists":
		return e.evaluateManifestExists(sig.Pattern)
	case "file_extension":
		return e.evaluateFileExtension(sig.Pattern)
	case "directory_name":
		return e.evaluateDirectoryName(sig.Pattern)
	default:
		return false, "", nil
	}
}

func (e *SignalEvaluator) evaluateFileContentPattern(pattern string) (bool, string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, "", nil
	}

	found := false

	err = filepath.Walk(e.repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if shouldSkipDir(path) {
			return filepath.SkipDir
		}
		if !isTextFile(path) {
			return nil
		}

		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()

		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			if re.MatchString(scanner.Text()) {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})

	if found {
		return true, "import pattern matched: " + pattern, err
	}
	return false, "", err
}

func (e *SignalEvaluator) evaluateFileExists(pattern string) (bool, string, error) {
	matches, err := filepath.Glob(filepath.Join(e.repoPath, pattern))
	if err != nil {
		return false, "", nil
	}
	if len(matches) > 0 {
		return true, "file found: " + pattern, nil
	}

	found := false
	err = filepath.Walk(e.repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if filepath.Base(path) == pattern {
			found = true
			return filepath.SkipAll
		}
		return nil
	})

	if found {
		return true, "file found: " + pattern, err
	}
	return false, "", err
}

func (e *SignalEvaluator) evaluateManifestExists(pattern string) (bool, string, error) {
	path := filepath.Join(e.repoPath, pattern)
	if _, err := os.Stat(path); err == nil {
		return true, "manifest found: " + pattern, nil
	}
	return false, "", nil
}

func (e *SignalEvaluator) evaluateFileExtension(ext string) (bool, string, error) {
	count := 0
	err := filepath.Walk(e.repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if shouldSkipDir(path) {
			return filepath.SkipDir
		}
		if filepath.Ext(path) == ext {
			count++
			if count >= 1 {
				return filepath.SkipAll
			}
		}
		return nil
	})

	if count > 0 {
		return true, "files with extension " + ext + " found", err
	}
	return false, "", err
}

func (e *SignalEvaluator) evaluateDirectoryName(name string) (bool, string, error) {
	found := false
	err := filepath.Walk(e.repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() && info.Name() == name {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if found {
		return true, "directory found: " + name, err
	}
	return false, "", err
}

func shouldSkipDir(path string) bool {
	base := filepath.Base(path)
	skipDirs := []string{".git", "node_modules", "vendor", ".tinkit", "__pycache__", ".venv", "venv"}
	for _, d := range skipDirs {
		if base == d {
			return true
		}
	}
	return false
}

func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	textExts := []string{
		".go", ".py", ".js", ".jsx", ".ts", ".tsx", ".java", ".rb", ".rs",
		".c", ".cpp", ".h", ".hpp", ".cs", ".php", ".swift", ".kt",
		".yml", ".yaml", ".json", ".toml", ".xml", ".html", ".css", ".scss",
		".md", ".txt", ".sh", ".bash", ".zsh", ".fish",
		".tf", ".hcl", ".sql", ".graphql", ".proto",
	}
	for _, t := range textExts {
		if ext == t {
			return true
		}
	}
	return false
}
