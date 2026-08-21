package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

// checkovMisconfigurationsFound is the exit code checkov uses to report that
// the scan completed and checks failed. It is a result, not a failure.
const checkovMisconfigurationsFound = 1

type CheckovAdapter struct{}

func NewCheckovAdapter() *CheckovAdapter {
	return &CheckovAdapter{}
}

func (a *CheckovAdapter) Name() string {
	return "checkov"
}

func (a *CheckovAdapter) Category() string {
	return "platforms"
}

func (a *CheckovAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["platforms"]
	return ok && entry.Status.ShouldRun()
}

func (a *CheckovAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	// --compact drops the code_block echo from every finding. Tinkit never
	// reports it, and on a large tree it is the bulk of the output.
	// "." rather than an absolute path, with the working directory set to the
	// repository below. checkov relativizes every finding against the process
	// working directory, and on Windows os.path.relpath raises
	// "path is on mount 'D:', start on mount 'C:'" when the two are on
	// different drives -- which checkov then turns into a crash, because its
	// frozen PyInstaller build has no `exit` builtin to handle it with. Scanning
	// any repository on a drive other than the one the shell is sitting on took
	// the platforms stage, and with it the whole scan, down.
	args := []string{"-d", ".", "--output", "json", "--quiet", "--compact"}
	for _, excl := range checkovSkipPaths(opts.ExcludePatterns) {
		args = append(args, "--skip-path", excl)
	}

	bin, installed := opts.Lookup("checkov")
	if !installed {
		return ToolNotInstalled("platforms", "checkov", tools.InstallHint("checkov")), nil
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		isExit := errors.As(err, &exitErr)
		// checkov also exits 1 when it crashes mid-run (an unparseable file, a
		// path it cannot relativize), and then writes nothing to stdout.
		// Treating that as "no misconfigurations" would report a clean tree
		// from a scan that never ran, which section 2.2 forbids.
		crashed := len(bytes.TrimSpace(output)) == 0
		if !isExit || exitErr.ExitCode() != checkovMisconfigurationsFound || crashed {
			return &CategoryResult{
				Category: "platforms",
				Status:   schema.StatusFailed,
				Reason:   commandFailureReason(err),
			}, nil
		}
	}

	platforms, findings, err := parseCheckovOutput(output)
	if err != nil {
		return &CategoryResult{
			Category: "platforms",
			Status:   schema.StatusFailed,
			Reason:   "parsing checkov output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 || len(platforms) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category:    "platforms",
		Status:      status,
		Platforms:   platforms,
		IaCFindings: findings,
	}, nil
}

// checkovReport is one framework's worth of results. checkov emits a single
// object when exactly one framework matched the tree and a JSON *array* of
// these when several did -- both shapes have to be handled.
//
// The previous struct decoded pass_checks/fail_checks/skip_checks at the top
// level. checkov nests them under "results" and names them passed_checks and
// failed_checks, so every scan decoded an empty struct and the platforms
// category reported succeeded_empty against a tree checkov itself flagged
// twelve times.
type checkovReport struct {
	CheckType string `json:"check_type"`
	Results   struct {
		FailedChecks  []checkovCheck `json:"failed_checks"`
		PassedChecks  []checkovCheck `json:"passed_checks"`
		SkippedChecks []checkovCheck `json:"skipped_checks"`
	} `json:"results"`
	Summary struct {
		Passed        int `json:"passed"`
		Failed        int `json:"failed"`
		Skipped       int `json:"skipped"`
		ParsingErrors int `json:"parsing_errors"`
		ResourceCount int `json:"resource_count"`
	} `json:"summary"`
}

type checkovCheck struct {
	CheckID     string `json:"check_id"`
	CheckName   string `json:"check_name"`
	CheckResult struct {
		Result string `json:"result"`
	} `json:"check_result"`
	FilePath      string `json:"file_path"`
	FileAbsPath   string `json:"file_abs_path"`
	RepoFilePath  string `json:"repo_file_path"`
	FileLineRange []int  `json:"file_line_range"`
	Resource      string `json:"resource"`
	// Severity is populated only for users with a Prisma Cloud API key;
	// it is null for everyone else.
	Severity  string `json:"severity"`
	Guideline string `json:"guideline"`
}

func parseCheckovOutput(output []byte) ([]string, []schema.Finding, error) {
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil, nil, nil
	}

	var reports []checkovReport
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &reports); err != nil {
			return nil, nil, err
		}
	} else {
		var single checkovReport
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, nil, err
		}
		reports = []checkovReport{single}
	}

	platforms := map[string]bool{}
	var findings []schema.Finding

	for _, report := range reports {
		// check_type names the framework checkov actually parsed the file
		// with, which is a far better platform signal than guessing from the
		// file extension.
		if p := platformForCheckType(report.CheckType); p != "" {
			platforms[p] = true
		}

		for _, check := range report.Results.FailedChecks {
			file := normalizeCheckovPath(check)
			if p := detectPlatform(file); p != "" {
				platforms[p] = true
			}

			start, end := 0, 0
			if len(check.FileLineRange) >= 2 {
				start, end = check.FileLineRange[0], check.FileLineRange[1]
			}

			severity := strings.ToLower(check.Severity)
			if severity == "" {
				severity = "medium"
			}

			findings = append(findings, schema.Finding{
				ID:         schema.ComputeFindingID("platforms", "checkov", check.CheckID, file, check.Resource),
				SourceTool: "checkov",
				RuleID:     check.CheckID,
				Severity:   severity,
				File:       file,
				LineStart:  start,
				LineEnd:    end,
				Message:    checkovMessage(check),
			})
		}
	}

	platformList := make([]string, 0, len(platforms))
	for p := range platforms {
		platformList = append(platformList, p)
	}
	// Map iteration order is randomized; §2.1 requires byte-identical output.
	sort.Strings(platformList)

	return platformList, findings, nil
}

// checkovMessage names the offending resource alongside the failed check, so a
// reader can act on the finding without opening the file.
func checkovMessage(check checkovCheck) string {
	if check.Resource == "" {
		return check.CheckName
	}
	return check.Resource + ": " + check.CheckName
}

// normalizeCheckovPath turns checkov's host-shaped path into a repo-relative
// forward-slash path. On Windows it reports "\main.tf"; leaving that in the
// output breaks cross-platform determinism (§2.1).
func normalizeCheckovPath(check checkovCheck) string {
	// file_path is relative to the directory passed to -d, which is what the
	// rest of Tinkit's output is relative to. repo_file_path looks similar but
	// is relative to the enclosing *git* root, so it is wrong whenever the
	// scanned tree is a subdirectory.
	path := check.FilePath
	if path == "" {
		path = check.RepoFilePath
	}
	if path == "" {
		path = check.FileAbsPath
	}
	path = pathfilter.Slash(path)
	return strings.TrimPrefix(path, "/")
}

// platformForCheckType maps checkov's framework identifier onto the display
// names Tinkit reports.
func platformForCheckType(checkType string) string {
	switch strings.ToLower(checkType) {
	case "terraform", "terraform_plan", "terraform_json":
		return "Terraform"
	case "dockerfile":
		return "Docker"
	case "kubernetes", "helm", "kustomize":
		return "Kubernetes"
	case "cloudformation":
		return "CloudFormation"
	case "serverless":
		return "Serverless"
	case "github_actions", "gitlab_ci", "circleci_pipelines", "azure_pipelines", "bitbucket_pipelines":
		return "CI/CD"
	case "ansible":
		return "Ansible"
	case "openapi":
		return "OpenAPI"
	case "secrets", "sca_package", "sca_image":
		// Reported by other categories; not a deployment platform.
		return ""
	default:
		return ""
	}
}

func detectPlatform(file string) string {
	lower := strings.ToLower(file)
	if strings.HasSuffix(lower, ".tf") || strings.HasSuffix(lower, ".tfvars") {
		return "Terraform"
	}
	if strings.Contains(lower, "dockerfile") {
		return "Docker"
	}
	if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
		if strings.Contains(lower, "k8s") || strings.Contains(lower, "kubernetes") || strings.Contains(lower, "deploy") {
			return "Kubernetes"
		}
	}
	if strings.Contains(lower, "cloudformation") {
		return "CloudFormation"
	}
	return ""
}

// checkovSkipPathSafe matches the exclusion patterns checkov can actually
// consume: plain literal path fragments.
var checkovSkipPathSafe = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// checkovSkipPaths filters Tinkit's exclusions down to what --skip-path can
// survive.
//
// --skip-path is documented as taking a regex, but checkov builds its combined
// pattern with
//
//	re.compile('|'.join(f"({excluded_paths})"))
//
// where excluded_paths is a *list*. The f-string renders the whole list to a
// string and join then separates it character by character, so every character
// of every pattern becomes its own alternative. A lone "*" is "nothing to
// repeat", a lone "[" is an unterminated character set, and checkov dies
// mid-run writing nothing to stdout -- which is exactly what the default
// config's "*.min.js" did to the platforms stage.
//
// Anything with a regex metacharacter is therefore dropped rather than
// translated. Excluding less than asked is a loss of tidiness; passing a
// pattern that kills the scan is a loss of the whole category.
func checkovSkipPaths(patterns []string) []string {
	out := make([]string, 0, len(patterns))
	for _, p := range patterns {
		p = strings.TrimSuffix(pathfilter.Slash(p), "/")
		if p == "" || !checkovSkipPathSafe.MatchString(p) {
			continue
		}
		out = append(out, p)
	}
	return out
}
