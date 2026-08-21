package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
)

// Design doc §5 assigns distinct exit codes and CI gates on them. main() maps
// an error to one through ExitCodeFor, so a code that never reaches that
// function is a code CI can never see.
func TestExitCodeFor(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"general failure", errors.New("something broke"), 1},
		{"invalid config", &config.ConfigError{Key: "mode", Message: "bad"}, config.ExitCodeConfigInvalid},
		{
			// Errors travel up through fmt.Errorf("...: %w", err) wrappers, and
			// a type assertion rather than errors.As would see only the
			// wrapper and report 1.
			"invalid config, wrapped twice",
			fmt.Errorf("loading config: %w", fmt.Errorf("parsing: %w", &config.ConfigError{Key: "mode", Message: "bad"})),
			config.ExitCodeConfigInvalid,
		},
		{"install failure is a general failure", &InstallError{Tools: []string{"checkov"}}, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExitCodeFor(tc.err); got != tc.want {
				t.Errorf("ExitCodeFor(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

// The unit test above covers the mapping; this one covers the wiring, by
// running the real binary and reading the code the shell actually sees. The two
// have been out of step before: main used to exit(1) unconditionally.
func TestExitCodes_AtTheProcessBoundary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}

	bin := buildBinary(t)

	t.Run("help exits 0", func(t *testing.T) {
		if code := runTinkit(t, bin, t.TempDir(), "--help"); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	})

	t.Run("unknown command exits 1", func(t *testing.T) {
		if code := runTinkit(t, bin, t.TempDir(), "definitely-not-a-command"); code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
	})

	t.Run("invalid config exits 2", func(t *testing.T) {
		repo := t.TempDir()
		// An unrecognized key: §12 makes that a hard failure rather than a
		// guess at what was meant.
		writeFile(t, filepath.Join(repo, "tinkit.config"), "mode: auto\nnot_a_real_key: 1\n")

		code := runTinkit(t, bin, repo, "check", repo)
		if code != config.ExitCodeConfigInvalid {
			t.Errorf("exit code = %d, want %d", code, config.ExitCodeConfigInvalid)
		}
	})

	t.Run("invalid mode exits 2", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "tinkit.config"), "mode: sideways\n")

		code := runTinkit(t, bin, repo, "check", repo)
		if code != config.ExitCodeConfigInvalid {
			t.Errorf("exit code = %d, want %d", code, config.ExitCodeConfigInvalid)
		}
	})

	t.Run("scan without a check exits 1", func(t *testing.T) {
		repo := t.TempDir()
		if code := runTinkit(t, bin, repo, "scan", repo); code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
	})

	// §9: a lockfile that does not describe the installed tools must hard-fail
	// rather than produce output the lockfile misdescribes. Here nothing is
	// installed at all, which is the same class of mismatch.
	t.Run("lockfile mismatch exits 4", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "main.py"), "print('hello')\n")

		if code := runTinkit(t, bin, repo, "check", repo); code != 0 {
			t.Fatalf("check exit code = %d, want 0", code)
		}

		writeFile(t, filepath.Join(repo, "tinkit.lock"),
			"lock_schema_version: \"1.0\"\ntinkit_cli_version: 0.1.0\ntools:\n    ripgrep:\n        binary_version: 15.2.0\n")

		// TINKIT_HOME would redirect the bin directory at an installed
		// toolchain and defeat the point of the case.
		if code := runTinkitEnv(t, bin, repo, []string{"TINKIT_HOME="}, "scan", repo); code != 4 {
			t.Errorf("exit code = %d, want 4", code)
		}
	})
}

func buildBinary(t *testing.T) string {
	t.Helper()

	bin := filepath.Join(t.TempDir(), "tinkit")
	if isWindows() {
		bin += ".exe"
	}

	cmd := exec.Command("go", "build", "-o", bin, "github.com/rayyan-41/Tinkit/cmd/tinkit")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building tinkit: %v\n%s", err, out)
	}
	return bin
}

// runTinkit runs the binary and returns the exit code the shell would see.
func runTinkit(t *testing.T, bin, dir string, args ...string) int {
	t.Helper()
	return runTinkitEnv(t, bin, dir, nil, args...)
}

func runTinkitEnv(t *testing.T, bin, dir string, env []string, args ...string) int {
	t.Helper()

	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("running %s %s: %v\n%s", bin, strings.Join(args, " "), err, out)
	}
	return exitErr.ExitCode()
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isWindows() bool { return filepath.Separator == '\\' }
