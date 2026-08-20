package schema

type Status string

const (
	StatusNotApplicable  Status = "not_applicable"
	StatusSucceededEmpty Status = "succeeded_empty"
	StatusSucceeded      Status = "succeeded"
	StatusFailed         Status = "failed"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

type GroupingStrategy string

const (
	GroupByRoutePrefix     GroupingStrategy = "route_prefix"
	GroupByDirectoryPrefix GroupingStrategy = "directory_prefix"
	GroupByFilenameStem    GroupingStrategy = "filename_stem_cluster"
	GroupBySizePagination  GroupingStrategy = "size_pagination"
)

type CodeOrgStyle string

const (
	StyleDomainOrganized CodeOrgStyle = "domain_organized"
	StyleLayerOrganized  CodeOrgStyle = "layer_organized"
	StyleHybrid          CodeOrgStyle = "hybrid"
	StyleFlat            CodeOrgStyle = "flat"
)

// Applicability is the verdict on whether a stage should run at all, from
// design doc §7.7. It is deliberately a separate enum from Status.
//
// The applicability table used to reuse Status and report "succeeded" for a
// stage that had not been attempted yet, conflating "we will run this" with
// "this ran successfully" -- exactly the collapse §2.2 forbids, and "uncertain"
// had nowhere to live at all.
type Applicability string

const (
	// ApplicableYes: the stage applies and will be attempted.
	ApplicableYes Applicability = "applicable"
	// ApplicableNo: the stage does not apply and is never attempted.
	ApplicableNo Applicability = "not_applicable"
	// ApplicableUncertain: the signals are ambiguous. Tinkit attempts the
	// stage rather than silently dropping a category, and says so.
	ApplicableUncertain Applicability = "uncertain"
)

// ShouldRun reports whether a stage with this verdict is attempted. Uncertain
// runs: a false negative loses a whole category, while a false positive costs
// one stage that reports succeeded_empty.
func (a Applicability) ShouldRun() bool {
	return a != ApplicableNo
}
