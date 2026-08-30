package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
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

	platforms, findings, reports, err := parseCheckovOutput(output)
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

	result := &CategoryResult{
		Category:    "platforms",
		Status:      status,
		Platforms:   platforms,
		IaCFindings: findings,
	}

	// Coverage: checkov was invoked, but it does not have a framework for
	// every IaC file the detector recognises. Compose files are the
	// motivating case: checkov 3.x has no docker_compose framework at all,
	// so a compose file contributes nothing and the category reads as
	// "scanned, clean" when the honest statement is "scanned with a tool
	// that cannot read this input".
	//
	// This runs whatever the status is. The first version computed it only
	// on succeeded_empty, which hid the gap in the commonest shape of all:
	// a repo with a Dockerfile checkov reads and a compose.yml it cannot,
	// where the findings from the Dockerfile make the status succeeded and
	// the unread compose file disappears.
	result.Coverage = buildCheckovCoverage(repoPath, reports, opts)

	return result, nil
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

func parseCheckovOutput(output []byte) ([]string, []schema.Finding, []checkovReport, error) {
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil, nil, nil, nil
	}

	var reports []checkovReport
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &reports); err != nil {
			return nil, nil, nil, err
		}
	} else {
		var single checkovReport
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, nil, nil, err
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

			// Route through the shared normaliser so checkov's severity
			// values land on the same five bands every other adapter uses.
			// checkov reports "LOW"/"MEDIUM"/"HIGH"/"CRITICAL" when a
			// Prisma Cloud API key is configured, and null otherwise.
			// NormalizeSeverity handles all of these; the empty case
			// yields "unknown", but checkov's own docs treat null as
			// medium-equivalent, so we preserve that default.
			severity := schema.NormalizeSeverity(check.Severity)
			if severity == schema.SeverityUnknown && check.Severity == "" {
				severity = schema.SeverityMedium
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

	return platformList, findings, reports, nil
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

// iacFilenames are the exact filenames the IaC detector recognises via
// file_exists signals (iac.yaml). A file matching one of these names is an
// IaC input regardless of its extension.
var iacFilenames = []string{
	"Dockerfile",
	"docker-compose.yml",
	"docker-compose.yaml",
	"compose.yml",
	"compose.yaml",
}

// iacExtensions are the file extensions the IaC detector recognises via
// file_extension signals. A file with one of these extensions is an IaC
// input even if its name is not in iacFilenames.
var iacExtensions = []string{
	".tf",
	".tfvars",
}

// buildCheckovCoverage walks the repository for IaC files the detector
// recognises and compares them with what checkov actually reported on. The
// difference is inputs_skipped, with a reason naming checkov and its probed
// version -- "unsupported" alone is not a reason.
//
// This runs only when checkov returned no findings and no platforms, because
// a non-empty result already proves checkov read something. The motivating
// case is a compose-only repo: checkov was invoked (so the stage is
// succeeded, not not_applicable) but has no docker-compose framework, so it
// returned nothing, and the honest statement is "tool cannot read this
// input" rather than "scanned, clean".
func buildCheckovCoverage(repoPath string, reports []checkovReport, opts RunOptions) *schema.Coverage {
	// Collect the files checkov actually reported on, normalised to
	// forward-slash repo-relative paths. A file that appears in any
	// report's check list was read by checkov, regardless of whether the
	// check passed or failed.
	analyzedSet := map[string]bool{}
	for _, report := range reports {
		for _, check := range report.Results.FailedChecks {
			analyzedSet[normalizeCheckovPath(check)] = true
		}
		for _, check := range report.Results.PassedChecks {
			analyzedSet[normalizeCheckovPath(check)] = true
		}
		for _, check := range report.Results.SkippedChecks {
			analyzedSet[normalizeCheckovPath(check)] = true
		}
	}

	// Walk the repo for IaC files the detector recognises. The walk uses
	// the same skip-dir logic as the detector itself (pathfilter.SkipDir)
	// so excluded directories are not counted as present.
	var inputsPresent []string
	filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != repoPath && pathfilter.SkipDir(path) {
				return filepath.SkipDir
			}
			return nil
		}
		name := info.Name()
		for _, iac := range iacFilenames {
			if name == iac {
				rel, relErr := filepath.Rel(repoPath, path)
				if relErr != nil {
					return nil
				}
				inputsPresent = append(inputsPresent, pathfilter.Slash(rel))
				return nil
			}
		}
		ext := strings.ToLower(filepath.Ext(path))
		for _, iacExt := range iacExtensions {
			if ext == iacExt {
				rel, relErr := filepath.Rel(repoPath, path)
				if relErr != nil {
					return nil
				}
				inputsPresent = append(inputsPresent, pathfilter.Slash(rel))
				return nil
			}
		}
		return nil
	})

	if len(inputsPresent) == 0 {
		return nil
	}
	sort.Strings(inputsPresent)

	// The version comes from tinkit.lock via RunOptions rather than from
	// probing the binary: checkov is a PyInstaller bundle that takes about
	// 21 seconds just to print its version, and paying that on every scan
	// to fill in a string is the multiplicative cost the agent guide's
	// section 4 warns about.
	version := opts.ToolVersions["checkov"]

	var inputsAnalyzed []string
	var inputsSkipped []schema.SkippedInput
	for _, p := range inputsPresent {
		if analyzedSet[p] {
			inputsAnalyzed = append(inputsAnalyzed, p)
		} else {
			inputsSkipped = append(inputsSkipped, schema.SkippedInput{
				Path:   p,
				Reason: skipReason(p, version),
			})
		}
	}

	if len(inputsSkipped) == 0 {
		return nil
	}

	// §2.1: inputs_skipped sorts by path, then reason. The list is built
	// from a sorted inputsPresent, so path order is already stable; ties
	// on path (same file, different reason) break on reason.
	sort.Slice(inputsSkipped, func(i, j int) bool {
		if inputsSkipped[i].Path != inputsSkipped[j].Path {
			return inputsSkipped[i].Path < inputsSkipped[j].Path
		}
		return inputsSkipped[i].Reason < inputsSkipped[j].Reason
	})

	// Empty slices rather than nil: a nil slice marshals to null, and a
	// consumer reading "inputs_analyzed": null cannot tell it apart from a
	// field that was never populated.
	if inputsAnalyzed == nil {
		inputsAnalyzed = []string{}
	}
	return &schema.Coverage{
		InputsPresent:  inputsPresent,
		InputsAnalyzed: inputsAnalyzed,
		InputsSkipped:  inputsSkipped,
	}
}

// composeFilenames are the Compose Spec filenames. checkov 3.x has no
// docker_compose framework -- verified three ways against a real clone:
// `checkov -d .` on a compose-only repo returns check_type None with 0
// passed and 0 failed; renaming compose.yml to docker-compose.yml changes
// nothing; and --framework docker_compose is not a valid framework name and
// exits 2. So a compose file is skipped for a reason we can state exactly.
var composeFilenames = map[string]bool{
	"docker-compose.yml":  true,
	"docker-compose.yaml": true,
	"compose.yml":         true,
	"compose.yaml":        true,
}

// skipReason explains why checkov reported nothing for a file.
//
// It is per-file because the first version gave every skipped input the
// compose reason, so a .tf file checkov happened not to report on was
// labelled with a docker_compose explanation that had nothing to do with it.
// A fabricated reason is worse than a vague one: the whole point of coverage
// is that a reader can trust what it says.
func skipReason(relPath, version string) string {
	// The version is dropped rather than faked when the scanned repo has
	// no tinkit.lock to read it from. "checkov (version unknown) has no
	// docker_compose framework" reads as a defect in the reason itself;
	// the tool and the gap are the part a reader acts on, and the
	// manifest carries the version under tool_versions when it is known.
	tool := "checkov"
	if version != "" {
		tool += " " + version
	}
	if composeFilenames[strings.ToLower(path.Base(relPath))] {
		return tool + " has no docker_compose framework"
	}
	return tool + " reported no results for this file"
}
