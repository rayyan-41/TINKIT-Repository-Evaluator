package adapters

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type OSVScannerAdapter struct{}

func NewOSVScannerAdapter() *OSVScannerAdapter {
	return &OSVScannerAdapter{}
}

func (a *OSVScannerAdapter) Name() string {
	return "osv-scanner"
}

func (a *OSVScannerAdapter) Category() string {
	return "dependencies"
}

func (a *OSVScannerAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["sca"]
	return ok && entry.Status != schema.StatusNotApplicable
}

// osvVulnerabilitiesFound is the exit code osv-scanner uses to report that the
// scan succeeded and found vulnerabilities. It is a result, not a failure.
const osvVulnerabilitiesFound = 1

func (a *OSVScannerAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	// osv-scanner v2 replaced v1's `scan --json` with `scan source --format
	// json`. The catalog pins v2, so the v1 invocation failed with exit 127 and
	// "flag provided but not defined: -json" -- the adapter and the pinned tool
	// version disagreed. The JSON shape is unchanged between the two, so only
	// the command line needed to move.
	bin, installed := opts.Lookup("osv-scanner")
	if !installed {
		return ToolNotInstalled("dependencies", "osv-scanner", tools.InstallHint("osv-scanner")), nil
	}

	cmd := exec.CommandContext(ctx, bin, "scan", "source", "--format", "json", repoPath)
	output, err := cmd.Output()
	if err != nil {
		exitErr, isExit := err.(*exec.ExitError)
		if !isExit || exitErr.ExitCode() != osvVulnerabilitiesFound {
			reason := err.Error()
			if isExit && len(exitErr.Stderr) > 0 {
				reason = reason + ": " + strings.TrimSpace(string(exitErr.Stderr))
			}
			return &CategoryResult{
				Category: "dependencies",
				Status:   schema.StatusFailed,
				Reason:   reason,
			}, nil
		}
	}

	packages, err := parseOSVScannerOutput(output)
	if err != nil {
		return &CategoryResult{
			Category: "dependencies",
			Status:   schema.StatusFailed,
			Reason:   "parsing osv-scanner output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(packages) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "dependencies",
		Status:   status,
		Packages: packages,
	}, nil
}

type osvScannerResult struct {
	Results []struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Packages []struct {
			Package struct {
				Name      string `json:"name"`
				Version   string `json:"version"`
				Ecosystem string `json:"ecosystem"`
			} `json:"package"`
			// Groups carry osv-scanner's own rolled-up max_severity, which is a
			// plain CVSS base score and the most useful severity signal on offer.
			Groups []struct {
				IDs         []string `json:"ids"`
				MaxSeverity string   `json:"max_severity"`
			} `json:"groups"`
			Vulnerabilities []osvVulnerability `json:"vulnerabilities"`
		} `json:"packages"`
	} `json:"results"`
}

func parseOSVScannerOutput(output []byte) ([]schema.Package, error) {
	var result osvScannerResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var packages []schema.Package

	for _, r := range result.Results {
		for _, p := range r.Packages {
			key := p.Package.Name + "@" + p.Package.Version
			if seen[key] {
				continue
			}
			seen[key] = true

			pkg := schema.Package{
				Name:      p.Package.Name,
				Version:   p.Package.Version,
				Ecosystem: p.Package.Ecosystem,
			}

			// osv-scanner reports the rolled-up score per group of aliased
			// advisories, not per vulnerability.
			maxSeverity := map[string]string{}
			for _, g := range p.Groups {
				for _, id := range g.IDs {
					maxSeverity[id] = g.MaxSeverity
				}
			}

			for _, v := range p.Vulnerabilities {
				pkg.Vulnerabilities = append(pkg.Vulnerabilities, schema.Vulnerability{
					ID:           v.ID,
					Severity:     v.severityLabel(maxSeverity[v.ID]),
					FixedVersion: v.fixedVersion(),
				})
			}

			packages = append(packages, pkg)
		}
	}

	return packages, nil
}

// osvVulnerability mirrors the parts of the OSV schema Tinkit reports.
//
// The previous struct declared severity as a string and had no notion of where
// a fixed version lives. OSV defines severity as an *array* of scoring entries
// and records fixes as range events, so decoding failed outright with
// "cannot unmarshal array into Go struct field ... severity of type string" --
// the dependencies stage could never have succeeded against real output.
type osvVulnerability struct {
	ID       string `json:"id"`
	Severity []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	Affected []struct {
		Ranges []struct {
			Type   string `json:"type"`
			Events []struct {
				Introduced string `json:"introduced"`
				Fixed      string `json:"fixed"`
			} `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
}

// severityLabel maps a CVSS base score onto the high/medium/low scale used
// across Tinkit's output. maxScore is osv-scanner's own rolled-up figure, which
// is preferred when present because it accounts for aliased advisories.
func (v osvVulnerability) severityLabel(maxScore string) string {
	score := maxScore
	if score == "" {
		for _, s := range v.Severity {
			if s.Score != "" && !strings.HasPrefix(s.Score, "CVSS:") {
				score = s.Score
				break
			}
		}
	}

	f, err := strconv.ParseFloat(score, 64)
	if err != nil {
		return "unknown"
	}

	// CVSS v3 qualitative bands.
	switch {
	case f >= 9.0:
		return "critical"
	case f >= 7.0:
		return "high"
	case f >= 4.0:
		return "medium"
	case f > 0:
		return "low"
	default:
		return "unknown"
	}
}

// fixedVersion returns the ecosystem version that resolves the advisory.
// GIT ranges are skipped: a commit SHA is not something a user can pin to.
func (v osvVulnerability) fixedVersion() string {
	for _, a := range v.Affected {
		for _, r := range a.Ranges {
			if r.Type != "ECOSYSTEM" && r.Type != "SEMVER" {
				continue
			}
			for _, e := range r.Events {
				if e.Fixed != "" {
					return e.Fixed
				}
			}
		}
	}
	return ""
}
