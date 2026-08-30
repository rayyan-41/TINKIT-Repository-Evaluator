package adapters

import (
	"sort"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// Extractor is one entry in the single registry that both check and scan use
// to agree on which detector rules have extraction logic behind them. Before
// this registry existed, check.go's isORM/isWebFramework and the adapter
// dispatch switches were two unrelated lists that drifted apart four times;
// adding a detector rule without a parser silently lied to the user. Now both
// sides read from here, and the contract test in internal/engine asserts the
// registry stays in sync with the embedded YAML rules.
type Extractor struct {
	// Rule is the detector rule name, spelled exactly as
	// internal/engine/detector/rules/data/*.yaml spells it.
	Rule string
	// Category is "db" or "api", matching the rule's YAML category.
	Category string
	// Kind is the dispatch key the adapter switch already uses. For db entries
	// it also distinguishes ORM-backed extractors (Kind != "sql_ddl") from the
	// raw DDL path, so check.go can report the accurate reason to the user.
	Kind string
	// Extensions are the file extensions this extractor claims.
	Extensions []string
	// ParseTables is the parser a db entry dispatches to. It lives in the
	// registry rather than in a switch because a switch is a second list:
	// the first version of this dispatch read kinds[0] and fell through to
	// the Python parser for anything it did not name, so a db extractor
	// added without a matching case would have had its files silently
	// handed to the wrong parser -- the drift this registry exists to
	// prevent, reintroduced one level down. Nil for api entries, whose
	// extraction is a set of regex branches inside one line scan rather
	// than a per-file parser.
	ParseTables func(path string) ([]schema.Table, error)
}

// ExtractorRegistry is the complete, authoritative list of detector rules that
// have extraction logic behind them. Every entry here must name a rule that
// exists in the embedded YAML, and every db/api rule in the YAML must have an
// entry here -- the contract test in internal/engine enforces both directions.
var ExtractorRegistry = []Extractor{
	{Rule: "ActiveRecord", Category: "db", Kind: "activerecord", Extensions: []string{".rb"}, ParseTables: extractActiveRecordTables},
	{Rule: "Django", Category: "api", Kind: "django", Extensions: []string{".py"}},
	{Rule: "Django ORM", Category: "db", Kind: "python_orm", Extensions: []string{".py"}, ParseTables: extractTablesFromFile},
	{Rule: "Express", Category: "api", Kind: "express", Extensions: []string{".js", ".ts"}},
	{Rule: "FastAPI", Category: "api", Kind: "fastapi", Extensions: []string{".py"}},
	{Rule: "Flask", Category: "api", Kind: "flask", Extensions: []string{".py"}},
	{Rule: "Hibernate", Category: "db", Kind: "hibernate", Extensions: []string{".java"}, ParseTables: extractJPATables},
	{Rule: "NestJS", Category: "api", Kind: "nest", Extensions: []string{".ts"}},
	{Rule: "Prisma", Category: "db", Kind: "prisma", Extensions: []string{".prisma"}, ParseTables: extractPrismaTables},
	{Rule: "Raw SQL DDL", Category: "db", Kind: "sql_ddl", Extensions: []string{".sql"}, ParseTables: extractSQLDDLTables},
	{Rule: "Ruby on Rails", Category: "api", Kind: "rails", Extensions: []string{".rb"}},
	{Rule: "SQLAlchemy", Category: "db", Kind: "python_orm", Extensions: []string{".py"}, ParseTables: extractTablesFromFile},
	{Rule: "Spring Boot", Category: "api", Kind: "spring", Extensions: []string{".java"}},
	{Rule: "TypeORM", Category: "db", Kind: "typeorm", Extensions: []string{".ts"}, ParseTables: extractTypeORMTables},
}

// byRule indexes the registry by rule name for O(1) lookups from check.go.
var byRule map[string]Extractor

// byCatKind indexes the registry by (category, kind) for dispatch switches.
var byCatKind map[string]map[string]Extractor

// byExtCat indexes the registry by (extension, category) for the file-walk
// gates in extractEndpoints and extractDBSchemas.
var byExtCat map[string]map[string][]Extractor

func init() {
	byRule = make(map[string]Extractor, len(ExtractorRegistry))
	byCatKind = make(map[string]map[string]Extractor)
	byExtCat = make(map[string]map[string][]Extractor)

	for _, e := range ExtractorRegistry {
		byRule[e.Rule] = e

		if byCatKind[e.Category] == nil {
			byCatKind[e.Category] = make(map[string]Extractor)
		}
		byCatKind[e.Category][e.Kind] = e

		for _, ext := range e.Extensions {
			if byExtCat[ext] == nil {
				byExtCat[ext] = make(map[string][]Extractor)
			}
			byExtCat[ext][e.Category] = append(byExtCat[ext][e.Category], e)
		}
	}
}

// RuleExists reports whether the named rule has an entry in the registry.
func RuleExists(rule string) bool {
	_, ok := byRule[rule]
	return ok
}

// ExtractorsForExt returns the Kind of every registry entry in the given
// category that claims the given extension, sorted for deterministic output.
// A .ts extension returns ["express", "nest"] in that order, never depending
// on registry insertion order (section 2.1).
func ExtractorsForExt(ext, category string) []string {
	catMap, ok := byExtCat[ext]
	if !ok {
		return nil
	}
	entries, ok := catMap[category]
	if !ok || len(entries) == 0 {
		return nil
	}
	// Deduplicated: SQLAlchemy and Django ORM are two rules behind one
	// parser, so .py names the kind python_orm once rather than twice.
	seen := make(map[string]bool, len(entries))
	kinds := make([]string, 0, len(entries))
	for _, e := range entries {
		if seen[e.Kind] {
			continue
		}
		seen[e.Kind] = true
		kinds = append(kinds, e.Kind)
	}
	sort.Strings(kinds)
	return kinds
}

// CategoryExtensions returns the sorted, deduplicated set of file extensions
// claimed by any extractor in the given category. Used by the file-walk gates
// to decide whether a file's extension is worth processing.
func CategoryExtensions(category string) []string {
	seen := make(map[string]bool)
	for ext, catMap := range byExtCat {
		if entries, ok := catMap[category]; ok && len(entries) > 0 {
			seen[ext] = true
		}
	}
	exts := make([]string, 0, len(seen))
	for ext := range seen {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	return exts
}

// IsORMRule reports whether the named rule is a db-category extractor whose
// Kind is not "sql_ddl". Raw SQL DDL is a second, independent path to the same
// applicable status; check.go reports a different, deliberately accurate reason
// for it ("SQL DDL detected" rather than "ORM detected", because a reader told
// "ORM detected" would go looking for one that does not exist in the repo).
func IsORMRule(rule string) bool {
	e, ok := byRule[rule]
	return ok && e.Category == "db" && e.Kind != "sql_ddl"
}

// IsWebFrameworkRule reports whether the named rule is an api-category
// extractor.
func IsWebFrameworkRule(rule string) bool {
	e, ok := byRule[rule]
	return ok && e.Category == "api"
}

// DBParsersForExt returns one parser per distinct db extractor kind claiming
// the extension, in sorted kind order.
//
// It returns parsers rather than kinds so the caller has nothing left to
// switch on. The dispatch it replaced took kinds[0] and let everything it did
// not name fall through to the Python parser, which was right only because
// the two rules sharing .py happen to share a parser -- an accident, not a
// guarantee, and the next db extractor added to the registry would have been
// silently skipped or misrouted.
func DBParsersForExt(ext string) []func(path string) ([]schema.Table, error) {
	kinds := ExtractorsForExt(ext, "db")
	if len(kinds) == 0 {
		return nil
	}
	parsers := make([]func(path string) ([]schema.Table, error), 0, len(kinds))
	for _, kind := range kinds {
		e, ok := byCatKind["db"][kind]
		if !ok || e.ParseTables == nil {
			continue
		}
		parsers = append(parsers, e.ParseTables)
	}
	return parsers
}
