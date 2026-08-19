package tools

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// semverRe pulls an X.Y.Z out of a --version banner. Tools format these very
// differently ("ripgrep 15.2.0", "trufflehog 3.97.0", "osv-scanner version:
// 2.5.1"), so the version is located rather than parsed positionally.
var semverRe = regexp.MustCompile(`\b(\d+\.\d+\.\d+)\b`)

// versionProbeTimeout bounds a `--version` call. These return instantly when
// healthy; a hang means a broken install and should not stall a scan.
const versionProbeTimeout = 10 * time.Second

// InstalledVersion asks a binary what version it is.
//
// This is what design doc §9's mismatch guarantee actually requires. The
// previous check compared the lockfile against the catalog constant compiled
// into Tinkit, which only ever detected "this lockfile predates this build" --
// never the case the design describes, where the installed binary does not
// match the pinned version. A hand-swapped binary went unnoticed, silently
// breaking determinism.
func InstalledVersion(binaryPath string) (string, bool) {
	for _, flag := range []string{"--version", "version", "-V"} {
		ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
		out, err := exec.CommandContext(ctx, binaryPath, flag).CombinedOutput()
		cancel()
		if err != nil && len(out) == 0 {
			continue
		}
		if m := semverRe.FindStringSubmatch(string(out)); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// versionsMatch compares a lockfile version against a reported one, tolerating
// a leading "v".
func versionsMatch(want, got string) bool {
	return strings.TrimPrefix(want, "v") == strings.TrimPrefix(got, "v")
}
