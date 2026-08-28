package schema

type Finding struct {
	ID         string   `json:"id"`
	SourceTool string   `json:"source_tool"`
	RuleID     string   `json:"rule_id"`
	Severity   string   `json:"severity,omitempty"`
	CWE        []string `json:"cwe,omitempty"`
	File       string   `json:"file"`
	LineStart  int      `json:"line_start"`
	LineEnd    int      `json:"line_end"`
	Message    string   `json:"message"`
	FirstSeen  string   `json:"first_seen,omitempty"`
	Verified   *bool    `json:"verified,omitempty"`
	// Placeholder marks a finding whose raw value was classified as an
	// unfilled template (CHANGE_ME, a bare HOST/PORT/USERNAME/PASSWORD, an
	// <angle-bracket> stand-in) rather than a live credential. A real
	// repository's secrets stage once reported exactly one finding -- a
	// template file's dummy JDBC connection string -- while missing the real
	// hardcoded password elsewhere, and a consuming agent read the unmarked
	// finding as "no hardcoded credentials exist." Dropping the finding would
	// repeat that mistake in the other direction, so it is kept and labeled
	// instead: nil (and omitted from JSON) for every finding this
	// classification never ran on or did not match, true only when it did,
	// so pre-existing non-placeholder output stays byte-identical (§2.1).
	Placeholder *bool `json:"placeholder,omitempty"`
}

type Endpoint struct {
	Method       string `json:"method"`
	Path         string `json:"path"`
	Handler      string `json:"handler"`
	File         string `json:"file"`
	AuthRequired bool   `json:"auth_required"`
}

type CallEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Commit struct {
	SHA          string `json:"sha"`
	Message      string `json:"message"`
	Author       string `json:"author"`
	Date         string `json:"date"`
	FilesChanged int    `json:"files_changed"`
}

type Package struct {
	Name            string          `json:"name"`
	Version         string          `json:"version"`
	Ecosystem       string          `json:"ecosystem"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities,omitempty"`
}

type Vulnerability struct {
	ID           string `json:"id"`
	Severity     string `json:"severity"`
	FixedVersion string `json:"fixed_version,omitempty"`
}

type TableSchema struct {
	Source string  `json:"source"`
	Tables []Table `json:"tables"`
}

type Table struct {
	Name          string         `json:"name"`
	Columns       []Column       `json:"columns"`
	Relationships []Relationship `json:"relationships,omitempty"`
}

type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	PrimaryKey bool   `json:"primary_key,omitempty"`
	Unique     bool   `json:"unique,omitempty"`
	// Nullable is a pointer because "not declared" and "declared nullable"
	// are different facts, and an ORM's default differs by field type.
	Nullable *bool `json:"nullable,omitempty"`
	// Default is the expression as written in the model, not an evaluated
	// value -- "datetime.utcnow" is a callable, not a timestamp.
	Default string `json:"default,omitempty"`
	// ForeignKey is the reference as written, e.g. "users.id" for SQLAlchemy
	// or the model name for Django.
	ForeignKey string `json:"foreign_key,omitempty"`
}

type Relationship struct {
	ToTable string `json:"to_table"`
	Type    string `json:"type"`
}

type Language struct {
	Name      string  `json:"name"`
	LOC       int     `json:"loc"`
	FileCount int     `json:"file_count"`
	Percent   float64 `json:"percent"`
}

type LargestFile struct {
	Path string `json:"path"`
	LOC  int    `json:"loc"`
}

type Framework struct {
	Name       string     `json:"name"`
	Category   string     `json:"category"`
	Confidence Confidence `json:"confidence"`
	Signals    []string   `json:"signals"`
}

type ToolVersion struct {
	BinaryVersion  string `json:"binary_version"`
	DatasetVersion string `json:"dataset_version,omitempty"`
	Enabled        *bool  `json:"enabled,omitempty"`
}

type ApplicabilityEntry struct {
	Status Applicability `json:"status"`
	Tools  []string      `json:"tools"`
	Reason string        `json:"reason"`
}
