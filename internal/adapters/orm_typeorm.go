package adapters

import (
	"bufio"
	"os"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// TypeORM support exists because the database category reported succeeded_empty
// on every TypeORM repository. The check stage detects TypeORM and marks `db`
// applicable, but no extractor existed to parse TypeScript decorator-based
// models, so the adapter returned zero tables and the result was
// indistinguishable from a repo with no persistence layer.
//
// TypeORM uses TypeScript decorators above class and field declarations. The
// schema lives in annotations, not in the assignment itself, so it gets its own
// scanner rather than sharing the Python parser.
var (
	typeormEntityRe = regexp.MustCompile(`^\s*@Entity\s*(?:\(\s*(?:['"]([^'"]+)['"])?\s*\))?`)
	typeormClassRe  = regexp.MustCompile(`^\s*(?:export\s+)?class\s+(\w+)`)

	typeormColumnRe     = regexp.MustCompile(`^\s*@Column\s*(?:\(\s*(.*)\s*\))?`)
	typeormPrimaryGenRe = regexp.MustCompile(`^\s*@PrimaryGeneratedColumn\s*(?:\(\s*(.*)\s*\))?`)
	typeormPrimaryRe    = regexp.MustCompile(`^\s*@PrimaryColumn\s*(?:\(\s*(.*)\s*\))?`)

	typeormManyToOneRe  = regexp.MustCompile(`^\s*@ManyToOne\s*\(\s*(?:\(\s*\)\s*=>\s*(\w+))?`)
	typeormOneToManyRe  = regexp.MustCompile(`^\s*@OneToMany\s*\(\s*(?:\(\s*\)\s*=>\s*(\w+))?`)
	typeormOneToOneRe   = regexp.MustCompile(`^\s*@OneToOne\s*\(\s*(?:\(\s*\)\s*=>\s*(\w+))?`)
	typeormManyToManyRe = regexp.MustCompile(`^\s*@ManyToMany\s*\(\s*(?:\(\s*\)\s*=>\s*(\w+))?`)

	// A field declaration: name: type; with optional default.
	//
	// The anchor is `^\s*` rather than `^\s+` because the decorator is
	// stripped off the front of the line before this runs. Requiring
	// leading whitespace meant a field written on the same line as its
	// decorator -- `@PrimaryGeneratedColumn() id: number;`, which is
	// idiomatic TypeORM and the style TypeORM's own documentation uses --
	// matched nothing, so every entity written that way produced zero
	// columns, was dropped as empty, and the repository reported no
	// tables at all. That is the silent failure this extractor exists to
	// close, reintroduced one level down.
	typeormFieldRe = regexp.MustCompile(`^\s*(\w+)\s*:\s*(\w+(?:\[\])?)\s*(?:=\s*([^;]+?))?\s*;`)

	// A leading decorator: @Name, optionally with a balanced argument list.
	typeormLeadingDecoratorRe = regexp.MustCompile(`^\s*@\w+`)

	// Attribute parsing within decorator arguments.
	typeormLengthRe   = regexp.MustCompile(`length\s*:\s*(\d+)`)
	typeormUniqueRe   = regexp.MustCompile(`unique\s*:\s*true`)
	typeormNullableRe = regexp.MustCompile(`nullable\s*:\s*(true|false)`)
	typeormNameRe     = regexp.MustCompile(`name\s*:\s*['"]([^'"]+)['"]`)
)

// typeormFieldAnnotations accumulates the decorators sitting above a field.
type typeormFieldAnnotations struct {
	isPrimary      bool
	isGenerated    bool
	columnName     string
	unique         bool
	nullable       *bool
	relationKind   string
	relationTarget string
}

func (a *typeormFieldAnnotations) reset() { *a = typeormFieldAnnotations{} }

// extractTypeORMTables reads @Entity classes out of one .ts file.
func extractTypeORMTables(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		tables      []schema.Table
		table       *schema.Table
		pendingEnt  bool
		pendingName string
		ann         typeormFieldAnnotations
	)

	flush := func() {
		if table != nil {
			if len(table.Columns) > 0 {
				tables = append(tables, *table)
			}
			table = nil
		}
	}

	entityTable := typeORMEntityTables(path)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") {
			continue
		}

		// @Entity or @Entity('name') marks the next class as a table.
		if m := typeormEntityRe.FindStringSubmatch(line); m != nil {
			pendingEnt = true
			pendingName = m[1] // may be empty if no argument
		}

		if m := typeormClassRe.FindStringSubmatch(line); m != nil {
			if pendingEnt {
				flush()
				name := pendingName
				if name == "" {
					// @Entity with no argument uses the class name, lowercased.
					name = strings.ToLower(m[1])
				}
				table = &schema.Table{Name: name}
			}
			pendingEnt = false
			pendingName = ""
			ann.reset()
		}

		if table != nil {
			collectTypeORMAnnotations(line, &ann)

			if m := typeormFieldRe.FindStringSubmatch(stripTypeORMDecorators(line)); m != nil {
				addTypeORMColumn(table, m[1], m[2], m[3], &ann, entityTable)
				ann.reset()
			}
		}
	}

	flush()
	return tables, scanner.Err()
}

func collectTypeORMAnnotations(line string, ann *typeormFieldAnnotations) {
	if typeormPrimaryGenRe.MatchString(line) {
		ann.isPrimary = true
		ann.isGenerated = true
	}
	if typeormPrimaryRe.MatchString(line) {
		ann.isPrimary = true
	}
	if m := typeormColumnRe.FindStringSubmatch(line); m != nil {
		attrs := m[1]
		if n := typeormNameRe.FindStringSubmatch(attrs); n != nil {
			ann.columnName = n[1]
		}
		if typeormUniqueRe.MatchString(attrs) {
			ann.unique = true
		}
		if m := typeormNullableRe.FindStringSubmatch(attrs); m != nil {
			v := m[1] == "true"
			ann.nullable = &v
		}
	}
	if m := typeormManyToOneRe.FindStringSubmatch(line); m != nil {
		ann.relationKind = "many_to_one"
		ann.relationTarget = m[1]
	}
	if m := typeormOneToManyRe.FindStringSubmatch(line); m != nil {
		ann.relationKind = "one_to_many"
		ann.relationTarget = m[1]
	}
	if m := typeormOneToOneRe.FindStringSubmatch(line); m != nil {
		ann.relationKind = "one_to_one"
		ann.relationTarget = m[1]
	}
	if m := typeormManyToManyRe.FindStringSubmatch(line); m != nil {
		ann.relationKind = "many_to_many"
		ann.relationTarget = m[1]
	}
}

func addTypeORMColumn(table *schema.Table, fieldName, fieldType, defaultExpr string, ann *typeormFieldAnnotations, entityTable map[string]string) {
	// A relationship field is an association, not a scalar column. It
	// contributes the relationship but no column.
	if ann.relationKind != "" && ann.relationTarget != "" {
		// The relationship names the table the target entity maps to, not
		// the entity class. @Entity('organizations') on class Org meant a
		// relation to Org was emitted as "org" while the table it refers
		// to is called "organizations", so a consumer joining relationships
		// to tables found nothing and had to go read the entity itself.
		target, ok := entityTable[ann.relationTarget]
		if !ok {
			target = strings.ToLower(ann.relationTarget)
		}
		addRelationship(table, target, ann.relationKind)
		return
	}

	name := ann.columnName
	if name == "" {
		name = fieldName
	}

	col := schema.Column{
		Name:       name,
		Type:       fieldType,
		PrimaryKey: ann.isPrimary,
		Unique:     ann.unique,
		Nullable:   ann.nullable,
	}
	if defaultExpr != "" {
		col.Default = strings.TrimSpace(defaultExpr)
	}
	table.Columns = append(table.Columns, col)
}

// stripTypeORMDecorators removes any decorators from the front of a line and
// returns what is left, so a field declaration can be read whether it sits on
// its own line or shares one with the decorators that annotate it.
//
// Both styles are idiomatic and both appear in TypeORM's documentation:
//
//	@Column()
//	email: string;
//
//	@Column({ length: 100 }) email: string;
//
// The argument list is walked with a paren counter rather than matched with a
// regular expression because a relation decorator nests parentheses --
// `@OneToMany(() => Member, m => m.org)` -- and a non-greedy match would stop
// at the first `)`, leaving `=> Member, m => m.org) members: Member[];` behind
// and reading `Member` as the field name.
func stripTypeORMDecorators(line string) string {
	rest := line
	for {
		loc := typeormLeadingDecoratorRe.FindStringIndex(rest)
		if loc == nil {
			return rest
		}
		rest = rest[loc[1]:]
		trimmed := strings.TrimLeft(rest, " 	")
		if !strings.HasPrefix(trimmed, "(") {
			// A bare decorator such as `@Index` with no argument list.
			rest = trimmed
			continue
		}
		depth := 0
		end := -1
		for i, r := range trimmed {
			switch r {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			// Unbalanced -- the argument list continues onto the next
			// line, so there is no field declaration on this one.
			return ""
		}
		rest = trimmed[end+1:]
	}
}

// typeORMEntityTables maps every entity class in a file to the table name it
// resolves to, so a relation decorator naming a class can be emitted as the
// table that class becomes.
//
// It reads the file a second time rather than deferring resolution because a
// relation can name an entity declared further down the same file, and a
// single forward pass would resolve it against a map that is not yet
// complete. An entity in another file is not resolvable here and keeps the
// lowercased class name, which is what the extractor emitted for every
// relation before.
func typeORMEntityTables(path string) map[string]string {
	out := make(map[string]string)
	content, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	pending := false
	pendingName := ""
	for _, line := range strings.Split(string(content), "\n") {
		if m := typeormEntityRe.FindStringSubmatch(line); m != nil {
			pending = true
			pendingName = m[1]
		}
		if m := typeormClassRe.FindStringSubmatch(line); m != nil {
			if pending {
				name := pendingName
				if name == "" {
					name = strings.ToLower(m[1])
				}
				out[m[1]] = name
			}
			pending = false
			pendingName = ""
		}
	}
	return out
}
