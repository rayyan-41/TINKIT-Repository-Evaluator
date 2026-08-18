package schema

type Status string

const (
	StatusNotApplicable Status = "not_applicable"
	StatusSucceededEmpty Status = "succeeded_empty"
	StatusSucceeded     Status = "succeeded"
	StatusFailed        Status = "failed"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

type GroupingStrategy string

const (
	GroupByRoutePrefix      GroupingStrategy = "route_prefix"
	GroupByDirectoryPrefix  GroupingStrategy = "directory_prefix"
	GroupByFilenameStem     GroupingStrategy = "filename_stem_cluster"
	GroupBySizePagination   GroupingStrategy = "size_pagination"
)

type CodeOrgStyle string

const (
	StyleDomainOrganized CodeOrgStyle = "domain_organized"
	StyleLayerOrganized  CodeOrgStyle = "layer_organized"
	StyleHybrid          CodeOrgStyle = "hybrid"
	StyleFlat            CodeOrgStyle = "flat"
)
