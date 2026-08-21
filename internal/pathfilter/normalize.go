package pathfilter

import (
	"path"
	"strings"
)

// Slash renders a path with forward slashes on every host.
//
// filepath.ToSlash is the obvious choice and the wrong one: it is a no-op
// wherever the host separator is already "/", so a path produced on Windows
// passes through unchanged when the same code runs on Linux. A tool's output is
// data, not a host path -- Tinkit reads it, and may read a recording of it, on
// a machine other than the one that produced it. Normalizing with the host's
// rules makes the parsed result depend on where the parsing happened, which is
// the determinism guarantee in section 2.1 read at the wrong scale: it has to
// hold across platforms, not merely across runs on one.
//
// This was not theoretical. Every adapter fixture in testdata was captured on
// Windows, and on Linux CI the parsers returned "\main.tf" and full
// "D:\..." paths where the tests -- and the manifest -- expect "main.tf" and
// "auth/routes.py".
func Slash(p string) string {
	return strings.ReplaceAll(p, `\`, "/")
}

// Relative turns a tool's reported path into a repo-relative, forward-slash
// path, and leaves it alone when it does not sit under the repository.
//
// Tools invoked with an absolute repo path echo that path back in every
// finding, so without this the output carries the scanning machine's directory
// layout -- as much a determinism break as a timestamp, and useless to anyone
// reading the report elsewhere.
//
// filepath.Rel cannot do this job for the same reason filepath.ToSlash cannot
// do Slash's: it splits on the host separator, so on Linux it sees a Windows
// path as one long filename and reports it whole.
func Relative(repoPath, reported string) string {
	if reported == "" {
		return ""
	}
	reported = path.Clean(Slash(reported))

	base := strings.TrimSuffix(Slash(repoPath), "/")
	if base == "" {
		return reported
	}
	base = path.Clean(base)
	if base == "." {
		return reported
	}

	if rel := strings.TrimPrefix(reported, base+"/"); rel != reported {
		return rel
	}
	return reported
}
