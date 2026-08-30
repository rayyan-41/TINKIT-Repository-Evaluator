package schema

import (
	"strconv"
	"strings"
)

// The five severity bands every adapter must produce. CVSS v3 defines these
// qualitative bands and OSV already emits them correctly; the SAST adapter
// previously folded CRITICAL into high, so a consumer asking "how many
// high-severity findings?" silently missed every finding whose underlying tool
// drew the distinction. Both adapters now route through this single list so
// the vocabulary is defined in exactly one place.
const (
	SeverityCritical = "critical"
	SeverityHigh     = "high"
	SeverityMedium   = "medium"
	SeverityLow      = "low"
	SeverityUnknown  = "unknown"
)

// ValidSeverities is the exhaustive set of legal severity values. A consumer
// can range over this to build a complete bucket set without guessing at
// strings that might appear.
var ValidSeverities = []string{
	SeverityCritical,
	SeverityHigh,
	SeverityMedium,
	SeverityLow,
	SeverityUnknown,
}

// NormalizeSeverity maps an arbitrary string onto one of the five bands.
// It is the single source of truth for the severity vocabulary: every adapter
// routes its tool-specific scale through here rather than maintaining its own
// mapping.
//
// The SAST engine emits ERROR/WARNING/INFO; CVSS scores are numeric strings.
// Both end at the same five values, but the input handling differs, so each
// adapter keeps its own interpretation of the raw tool output and calls the
// appropriate normaliser.
func NormalizeSeverity(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "CRITICAL":
		return SeverityCritical
	case "ERROR", "HIGH":
		return SeverityHigh
	case "WARNING", "MEDIUM":
		return SeverityMedium
	case "INFO", "LOW":
		return SeverityLow
	case "":
		return SeverityUnknown
	default:
		return SeverityUnknown
	}
}

// NormalizeCVSSSeverity maps a CVSS base score (as a string, as OSV and
// osv-scanner report it) onto the five bands using the CVSS v3 qualitative
// boundaries. An empty or unparseable score yields "unknown" rather than the
// empty string, because a findings_by_severity key of "" forced every consumer
// to special-case it.
func NormalizeCVSSSeverity(score string) string {
	f, err := strconv.ParseFloat(score, 64)
	if err != nil {
		return SeverityUnknown
	}

	switch {
	case f >= 9.0:
		return SeverityCritical
	case f >= 7.0:
		return SeverityHigh
	case f >= 4.0:
		return SeverityMedium
	case f > 0:
		return SeverityLow
	default:
		return SeverityUnknown
	}
}
