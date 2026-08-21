package tools

import (
	"os"
	"path/filepath"
	"testing"
)

// TINKIT_HOME is what makes the Docker image the initialized state (design doc
// sections 3 and 10): the binaries are baked into the image, outside whatever
// repository gets mounted at /repo.
func TestGetBinDir_HonoursHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv(HomeEnv, home)

	if got, want := GetBinDir("/repo"), filepath.Join(home, "bin"); got != want {
		t.Errorf("GetBinDir = %q, want %q", got, want)
	}
}

func TestGetBinDir_DefaultsToRepo(t *testing.T) {
	t.Setenv(HomeEnv, "")

	if got, want := GetBinDir("/repo"), filepath.Join("/repo", ".tinkit", "bin"); got != want {
		t.Errorf("GetBinDir = %q, want %q", got, want)
	}
}

func TestLockPath(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	t.Setenv(HomeEnv, home)

	// Neither exists yet: the repository's path is still what the error message
	// should name.
	if got, want := LockPath(repo), filepath.Join(repo, "tinkit.lock"); got != want {
		t.Errorf("with no lockfile anywhere: LockPath = %q, want %q", got, want)
	}

	homeLock := filepath.Join(home, "tinkit.lock")
	if err := os.WriteFile(homeLock, []byte("lock_schema_version: \"1.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A mounted repository that has never been through `tinkit init` carries no
	// lockfile; falling back to the image's keeps section 9's version check
	// alive rather than silently skipping it.
	if got := LockPath(repo); got != homeLock {
		t.Errorf("with only the home lockfile: LockPath = %q, want %q", got, homeLock)
	}

	repoLock := filepath.Join(repo, "tinkit.lock")
	if err := os.WriteFile(repoLock, []byte("lock_schema_version: \"1.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The repository's own lockfile describes the tools it was initialized
	// with, and wins.
	if got := LockPath(repo); got != repoLock {
		t.Errorf("with both lockfiles: LockPath = %q, want %q", got, repoLock)
	}
}
