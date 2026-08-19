package adapters

import (
	"context"
	"encoding/json"
	"os/exec"

	"github.com/rayyan-41/Tinkit/internal/schema"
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

func (a *OSVScannerAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	cmd := exec.CommandContext(ctx, opts.Tool("osv-scanner"), "scan", "--json", repoPath)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			_ = exitErr
			return &CategoryResult{
				Category: "dependencies",
				Status:   schema.StatusFailed,
				Reason:   err.Error(),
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
			Vulnerabilities []struct {
				ID       string `json:"id"`
				Severity string `json:"severity"`
				Fixed    string `json:"fixed"`
			} `json:"vulnerabilities"`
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

			for _, v := range p.Vulnerabilities {
				severity := v.Severity
				if severity == "" {
					severity = "unknown"
				}
				pkg.Vulnerabilities = append(pkg.Vulnerabilities, schema.Vulnerability{
					ID:           v.ID,
					Severity:     severity,
					FixedVersion: v.Fixed,
				})
			}

			packages = append(packages, pkg)
		}
	}

	return packages, nil
}
