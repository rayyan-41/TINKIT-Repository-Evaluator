package adapters

import (
	"testing"
)

func TestOSVScannerAdapter_Properties(t *testing.T) {
	a := NewOSVScannerAdapter()
	if a.Name() != "osv-scanner" {
		t.Errorf("expected osv-scanner, got %q", a.Name())
	}
	if a.Category() != "dependencies" {
		t.Errorf("expected dependencies, got %q", a.Category())
	}
}

// The fixture below is real `osv-scanner scan source --format json` output,
// trimmed. The previous fixture was invented: it declared severity as a plain
// string and put a "fixed" field directly on the vulnerability. OSV defines
// severity as an array of scoring entries and records fixes as range events,
// so the adapter decoded the fabricated shape happily and failed against every
// real scan with "cannot unmarshal array into ... severity of type string".
const osvRealOutput = `{
  "results": [
    {
      "source": {"path": "requirements.txt", "type": "lockfile"},
      "packages": [
        {
          "package": {"name": "fastapi", "version": "0.104.1", "ecosystem": "PyPI"},
          "groups": [
            {"ids": ["PYSEC-2024-38"], "aliases": ["CVE-2024-24762", "PYSEC-2024-38"], "max_severity": "7.5"}
          ],
          "vulnerabilities": [
            {
              "id": "PYSEC-2024-38",
              "aliases": ["CVE-2024-24762"],
              "severity": [
                {"score": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H", "type": "CVSS_V3"}
              ],
              "affected": [
                {
                  "package": {"name": "fastapi", "ecosystem": "PyPI"},
                  "ranges": [
                    {
                      "type": "GIT",
                      "repo": "https://github.com/tiangolo/fastapi",
                      "events": [{"introduced": "0"}, {"fixed": "9d34ad0ee8a0dfbbcce06f76c2d5d851085024fc"}]
                    },
                    {
                      "type": "ECOSYSTEM",
                      "events": [{"introduced": "0"}, {"fixed": "0.109.1"}]
                    }
                  ]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}`

func TestParseOSVScannerOutput(t *testing.T) {
	packages, err := parseOSVScannerOutput([]byte(osvRealOutput))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(packages))
	}

	pkg := packages[0]
	if pkg.Name != "fastapi" || pkg.Version != "0.104.1" || pkg.Ecosystem != "PyPI" {
		t.Errorf("unexpected package: %+v", pkg)
	}
	if len(pkg.Vulnerabilities) != 1 {
		t.Fatalf("expected 1 vulnerability, got %d", len(pkg.Vulnerabilities))
	}

	v := pkg.Vulnerabilities[0]
	if v.ID != "PYSEC-2024-38" {
		t.Errorf("unexpected id: %q", v.ID)
	}
	// 7.5 sits in the CVSS "high" band.
	if v.Severity != "high" {
		t.Errorf("expected high severity from a 7.5 score, got %q", v.Severity)
	}
	// The ECOSYSTEM range gives an installable version; the GIT range gives a
	// commit SHA, which is no use to someone pinning a dependency.
	if v.FixedVersion != "0.109.1" {
		t.Errorf("expected fixed version 0.109.1, got %q", v.FixedVersion)
	}
}

func TestOSVSeverityLabel(t *testing.T) {
	cases := map[string]string{
		"9.8": "critical",
		"7.5": "high",
		"5.3": "medium",
		"2.1": "low",
		"":    "unknown",
		"n/a": "unknown",
	}
	for score, want := range cases {
		var v osvVulnerability
		if got := v.severityLabel(score); got != want {
			t.Errorf("severityLabel(%q) = %q, want %q", score, got, want)
		}
	}
}

func TestParseOSVScannerOutput_Empty(t *testing.T) {
	packages, err := parseOSVScannerOutput([]byte(`{"results":[]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(packages) != 0 {
		t.Errorf("expected 0 packages, got %d", len(packages))
	}
}
