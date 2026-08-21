package pathfilter

import "testing"

// Both helpers must behave identically on every host: the inputs below are
// Windows paths, and the expectations do not change when the test runs on
// Linux. Written with filepath.ToSlash and filepath.Rel -- which is how this
// started -- every case here fails on CI while passing on a developer's
// Windows machine.
func TestSlash_IsHostIndependent(t *testing.T) {
	cases := map[string]string{
		`main.tf`:            "main.tf",
		`\main.tf`:           "/main.tf",
		`auth\routes.py`:     "auth/routes.py",
		`src\auth\routes.py`: "src/auth/routes.py",
		"auth/routes.py":     "auth/routes.py",
		"":                   "",
	}
	for in, want := range cases {
		if got := Slash(in); got != want {
			t.Errorf("Slash(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRelative(t *testing.T) {
	const winRepo = `D:\Code Repositories\repo`
	const posixRepo = "/home/runner/work/repo"

	cases := []struct {
		name, repo, reported, want string
	}{
		{"windows absolute", winRepo, winRepo + `\auth\routes.py`, "auth/routes.py"},
		{"windows trailing separator", winRepo + `\`, winRepo + `\Dockerfile`, "Dockerfile"},
		{"posix absolute", posixRepo, posixRepo + "/auth/routes.py", "auth/routes.py"},
		// A path outside the repository is normalized but not mangled into a
		// chain of "..", which no reader can resolve and no other stage emits.
		{"outside the repo", posixRepo, "/etc/hosts", "/etc/hosts"},
		{"already relative", posixRepo, "auth/routes.py", "auth/routes.py"},
		{"relative repo path", ".", "auth/routes.py", "auth/routes.py"},
		{"empty reported", posixRepo, "", ""},
		// A repo path that is a prefix of a *sibling* directory's name is not a
		// match: only a whole path segment counts.
		{"sibling prefix", posixRepo, posixRepo + "-backup/x.py", posixRepo + "-backup/x.py"},
	}

	for _, c := range cases {
		if got := Relative(c.repo, c.reported); got != c.want {
			t.Errorf("%s: Relative(%q, %q) = %q, want %q", c.name, c.repo, c.reported, got, c.want)
		}
	}
}
