package adapters

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

type ORMIntrospectAdapter struct{}

func NewORMIntrospectAdapter() *ORMIntrospectAdapter {
	return &ORMIntrospectAdapter{}
}

func (a *ORMIntrospectAdapter) Name() string {
	return "orm-introspect"
}

func (a *ORMIntrospectAdapter) Category() string {
	return "database"
}

func (a *ORMIntrospectAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["db"]
	return ok && entry.Status.ShouldRun()
}

func (a *ORMIntrospectAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	schemas, err := extractDBSchemas(repoPath, pathfilter.NewExcluder(opts.ExcludePatterns))
	if err != nil {
		return &CategoryResult{
			Category: "database",
			Status:   schema.StatusFailed,
			Reason:   err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(schemas) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "database",
		Status:   status,
		Schemas:  schemas,
	}, nil
}

func extractDBSchemas(repoPath string, excluder *pathfilter.Excluder) ([]schema.TableSchema, error) {
	var schemas []schema.TableSchema

	err := filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		rel, relErr := filepath.Rel(repoPath, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if info.IsDir() {
			// Skipping is decided on the directory entry itself. The previous
			// code tested the *parent* of every file and returned SkipDir from
			// a file callback, which skips the remainder of the containing
			// directory -- so whether a directory was pruned depended on which
			// file in it was visited first.
			if rel != "." && (pathfilter.SkipDir(path) || excluder.Matches(rel)) {
				return filepath.SkipDir
			}
			return nil
		}

		if excluder.Matches(rel) {
			return nil
		}

		ext := filepath.Ext(path)
		if len(ExtractorsForExt(ext, "db")) == 0 {
			return nil
		}

		var tables []schema.Table
		// The dispatch is keyed on the db extractor's Kind for this extension,
		// read from the single registry. The previous switch hardcoded every
		// extension; adding a new ORM without updating this switch silently
		// skipped its files. Now the extension gate above already confirmed a
		// db extractor claims this extension, so the switch only names the
		// parser each Kind maps to.
		kinds := ExtractorsForExt(ext, "db")
		kind := kinds[0]
		switch kind {
		case "hibernate":
			tables, err = extractJPATables(path)
		case "sql_ddl":
			tables, err = extractSQLDDLTables(path)
		case "prisma":
			tables, err = extractPrismaTables(path)
		case "typeorm":
			tables, err = extractTypeORMTables(path)
		case "activerecord":
			tables, err = extractActiveRecordTables(path)
		default:
			// SQLAlchemy and Django ORM both parse .py files through the same
			// introspection path; the default covers both.
			tables, err = extractTablesFromFile(path)
		}
		if err != nil || len(tables) == 0 {
			return nil
		}

		schemas = append(schemas, schema.TableSchema{
			// Forward slashes regardless of host, per section 2.1. This
			// reported "auth\models.py" on Windows and "auth/models.py"
			// elsewhere, so the same repo produced two different outputs.
			Source: rel,
			Tables: tables,
		})
		return nil
	})

	return schemas, err
}

var (
	sqlAlchemyModelRe = regexp.MustCompile(`^\s*class\s+(\w+)\(.*(?:Base|DeclarativeBase).*\)\s*:`)
	djangoModelRe     = regexp.MustCompile(`^\s*class\s+(\w+)\(.*models\.Model.*\)\s*:`)
	tableNameRe       = regexp.MustCompile(`__tablename__\s*=\s*["']([^"']+)["']`)
	djangoTableRe     = regexp.MustCompile(`db_table\s*=\s*["']([^"']+)["']`)

	// SQLAlchemy's classic Column() and 2.0's mapped_column() are the same
	// shape as far as introspection is concerned.
	sqlAlchemyColRe = regexp.MustCompile(`(\w+)\s*(?::\s*Mapped\[([^\]]+)\]\s*)?=\s*(?:Column|mapped_column)\s*\(`)
	djangoFieldRe   = regexp.MustCompile(`(\w+)\s*=\s*models\.(\w+)\s*\(`)
	foreignKeyRe    = regexp.MustCompile(`ForeignKey\(\s*["']([^"'.]+)`)
)

// pythonClassBody tracks how far a model class extends, so columns are never
// attributed to the class that happens to precede them at module level.
type pythonClassBody struct {
	table *schema.Table
	// indent is the class statement's own indentation. Anything at or left of
	// it has left the class body.
	indent int
}

func extractTablesFromFile(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var tables []schema.Table
	var current *pythonClassBody

	flush := func() {
		// A declarative base class matches the same "class X(Base)" shape as a
		// model but declares no columns. It is not a table, and emitting it as
		// one put an empty "base" table in the output.
		if current != nil {
			if len(current.table.Columns) > 0 {
				tables = append(tables, *current.table)
			}
			current = nil
		}
	}

	scanner := bufio.NewScanner(f)
	// Model files can carry long generated lines; the default 64KB limit
	// silently truncates a file mid-scan.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if m := sqlAlchemyModelRe.FindStringSubmatch(line); m != nil {
			flush()
			current = newClassBody(line, m[1])
			continue
		}
		if m := djangoModelRe.FindStringSubmatch(line); m != nil {
			flush()
			current = newClassBody(line, m[1])
			continue
		}

		if current == nil || trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// A line at or left of the class's own indentation ends the class.
		if lineIndent(line) <= current.indent {
			flush()
			continue
		}

		// The ORM's declared table name always wins over the class name.
		// Reporting "user" for a class annotated __tablename__ = 'users' names
		// a table that does not exist in the database.
		if m := tableNameRe.FindStringSubmatch(line); m != nil {
			current.table.Name = m[1]
			continue
		}
		if m := djangoTableRe.FindStringSubmatch(line); m != nil {
			current.table.Name = m[1]
			continue
		}

		if m := sqlAlchemyColRe.FindStringSubmatch(line); m != nil {
			args, ok := balancedArgs(line[strings.Index(line, m[0])+len(m[0])-1:])
			if !ok {
				continue
			}
			addSQLAlchemyColumn(current.table, m[1], m[2], args)
			continue
		}

		if m := djangoFieldRe.FindStringSubmatch(line); m != nil {
			args, _ := balancedArgs(line[strings.Index(line, m[0])+len(m[0])-1:])
			addDjangoField(current.table, m[1], m[2], args)
			continue
		}
	}

	flush()
	return tables, scanner.Err()
}

func newClassBody(line, name string) *pythonClassBody {
	// The class name is a fallback only; __tablename__ or Meta.db_table
	// replaces it when present.
	return &pythonClassBody{
		table:  &schema.Table{Name: strings.ToLower(name)},
		indent: lineIndent(line),
	}
}

func lineIndent(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			// Treat a tab as a single level; only relative depth matters.
			n += 4
		default:
			return n
		}
	}
	return n
}

// balancedArgs returns the argument text of a call, given a string starting at
// its opening parenthesis.
//
// The previous pattern was Column\(([^)]+)\), which stops at the first closing
// paren. On the project's own fixture that turned Column(String(50), unique=True)
// into the type "String(50" -- a truncated type reported as fact.
func balancedArgs(s string) (string, bool) {
	if len(s) == 0 || s[0] != '(' {
		return "", false
	}

	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
			if depth == 0 {
				return s[1:i], true
			}
		}
	}
	// An unbalanced call is a continuation onto the next line; report what
	// there is rather than silently truncating at a paren that closes nothing.
	return s[1:], false
}

// splitArgs splits a call's arguments on top-level commas, so that
// "String(50), unique=True" yields ["String(50)", "unique=True"] rather than
// splitting inside the type's own parentheses.
func splitArgs(args string) []string {
	var out []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(args); i++ {
		c := args[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(args[start:i]))
				start = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(args[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

// mappedType is the Python type from a SQLAlchemy 2.0 Mapped[...] annotation,
// empty for classic Column() declarations.
func addSQLAlchemyColumn(table *schema.Table, name, mappedType, args string) {
	parts := splitArgs(args)

	col := schema.Column{Name: name, Type: "unknown"}
	for i, p := range parts {
		// The type is the first positional argument. A leading string is the
		// explicit column name, not the type.
		if i == 0 && !strings.Contains(p, "=") && !strings.HasPrefix(p, "'") && !strings.HasPrefix(p, `"`) {
			col.Type = p
			continue
		}
		switch {
		case strings.HasPrefix(p, "primary_key"):
			col.PrimaryKey = strings.HasSuffix(p, "True")
		case strings.HasPrefix(p, "unique"):
			col.Unique = strings.HasSuffix(p, "True")
		case strings.HasPrefix(p, "nullable"):
			col.Nullable = boolPtr(strings.HasSuffix(p, "True"))
		case strings.HasPrefix(p, "default"):
			col.Default = strings.TrimSpace(strings.TrimPrefix(p, "default="))
		case strings.HasPrefix(p, "ForeignKey"):
			addRelationship(table, foreignKeyTarget(p), "many_to_one")
			col.ForeignKey = foreignKeyRef(p)
		}
	}

	// mapped_column(primary_key=True) carries no SQL type; the Mapped[...]
	// annotation is where the type lives in 2.0-style models.
	if col.Type == "unknown" && mappedType != "" {
		col.Type = strings.TrimSpace(mappedType)
	}

	// ForeignKey can also appear as a positional argument after the type.
	if col.ForeignKey == "" {
		for _, p := range parts {
			if strings.HasPrefix(p, "ForeignKey") {
				addRelationship(table, foreignKeyTarget(p), "many_to_one")
				col.ForeignKey = foreignKeyRef(p)
			}
		}
	}

	table.Columns = append(table.Columns, col)
}

func addDjangoField(table *schema.Table, name, fieldType, args string) {
	col := schema.Column{Name: name, Type: djangoFieldType(fieldType)}
	for _, p := range splitArgs(args) {
		switch {
		case strings.HasPrefix(p, "primary_key"):
			col.PrimaryKey = strings.HasSuffix(p, "True")
		case strings.HasPrefix(p, "unique"):
			col.Unique = strings.HasSuffix(p, "True")
		case strings.HasPrefix(p, "null"):
			col.Nullable = boolPtr(strings.HasSuffix(p, "True"))
		case strings.HasPrefix(p, "default"):
			col.Default = strings.TrimSpace(strings.TrimPrefix(p, "default="))
		}
	}
	if fieldType == "AutoField" || fieldType == "BigAutoField" {
		col.PrimaryKey = true
	}

	// Django names its relation targets by model, not by table. The model name
	// is reported as written; Django's real table name depends on the app
	// label, which is not knowable from the model file alone.
	if target := djangoRelationTarget(args); target != "" {
		switch fieldType {
		case "ForeignKey":
			addRelationship(table, target, "many_to_one")
			col.ForeignKey = target
		case "OneToOneField":
			addRelationship(table, target, "one_to_one")
			col.ForeignKey = target
		case "ManyToManyField":
			addRelationship(table, target, "many_to_many")
		}
	}

	table.Columns = append(table.Columns, col)
}

// foreignKeyTarget extracts the table a ForeignKey points at.
// ForeignKey('users.id') references table "users".
func foreignKeyTarget(expr string) string {
	if m := foreignKeyRe.FindStringSubmatch(expr); m != nil {
		return m[1]
	}
	return ""
}

// foreignKeyRef returns the full reference as written, "users.id".
func foreignKeyRef(expr string) string {
	start := strings.Index(expr, "ForeignKey")
	if start < 0 {
		return ""
	}
	args, _ := balancedArgs(expr[start+len("ForeignKey"):])
	parts := splitArgs(args)
	if len(parts) == 0 {
		return ""
	}
	return strings.Trim(parts[0], `'"`)
}

func djangoRelationTarget(args string) string {
	parts := splitArgs(args)
	if len(parts) == 0 {
		return ""
	}
	target := strings.Trim(parts[0], `'"`)
	if target == "" || strings.Contains(target, "=") {
		return ""
	}
	return target
}

func addRelationship(table *schema.Table, toTable, kind string) {
	if toTable == "" {
		return
	}
	for _, r := range table.Relationships {
		if r.ToTable == toTable && r.Type == kind {
			return
		}
	}
	table.Relationships = append(table.Relationships, schema.Relationship{
		ToTable: toTable,
		Type:    kind,
	})
}

func boolPtr(b bool) *bool { return &b }

func djangoFieldType(fieldType string) string {
	// Django's own field classes already end in "Field"; the relation fields
	// do not.
	switch fieldType {
	case "ForeignKey", "OneToOneField", "ManyToManyField":
		return fieldType
	}
	if strings.HasSuffix(fieldType, "Field") {
		return fieldType
	}
	return fieldType + "Field"
}
