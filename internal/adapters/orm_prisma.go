package adapters

import (
	"bufio"
	"os"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// Prisma support exists because the database category reported succeeded_empty
// on every Prisma repository. The check stage detects Prisma and marks `db`
// applicable, but no extractor existed to parse schema.prisma files, so the
// adapter returned zero tables and the result was indistinguishable from a repo
// with no persistence layer.
//
// Prisma's schema language is its own DSL, not a host language with annotations,
// so it gets its own scanner rather than sharing the Python or Java parsers.
var (
	prismaModelRe = regexp.MustCompile(`^\s*model\s+(\w+)\s*\{`)
	prismaMapRe   = regexp.MustCompile(`@@map\s*\(\s*"([^"]+)"\s*\)`)

	// A field line: name, type (possibly another model or []), optional ?
	// marker after the type, followed by optional attributes like @id,
	// @unique, @default(...). In Prisma, the optional marker comes after
	// the type: `name String?` means the field is nullable.
	prismaFieldRe = regexp.MustCompile(`^\s+(\w+)\s+(\w+)(\?)?(\[\])?\s*(.*)`)

	prismaIdRe      = regexp.MustCompile(`@id\b`)
	prismaUniqueRe  = regexp.MustCompile(`@unique\b`)
	prismaDefaultRe = regexp.MustCompile(`@default\s*\(`)
)

// extractPrismaTables reads model declarations from one .prisma file.
func extractPrismaTables(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		tables []schema.Table
		table  *schema.Table
	)

	// First pass: map every model name to the table it actually becomes,
	// so a relationship can name the table rather than the model.
	//
	// The two differ whenever a model carries @@map. Emitting the model
	// name meant a relationship pointed at "post" while the table it
	// referred to was called "blog_posts", so a consumer joining
	// relationships to tables found nothing and had to go back and read
	// the schema itself -- which is the work this output exists to have
	// already done.
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	modelTable := make(map[string]string)
	lastModel := ""
	for _, line := range strings.Split(string(content), "\n") {
		if m := prismaModelRe.FindStringSubmatch(line); m != nil {
			lastModel = m[1]
			modelTable[lastModel] = strings.ToLower(lastModel)
			continue
		}
		if m := prismaMapRe.FindStringSubmatch(line); m != nil && lastModel != "" {
			modelTable[lastModel] = m[1]
		}
	}

	flush := func() {
		if table != nil {
			if len(table.Columns) > 0 {
				tables = append(tables, *table)
			}
			table = nil
		}
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		if m := prismaModelRe.FindStringSubmatch(line); m != nil {
			flush()
			table = &schema.Table{Name: strings.ToLower(m[1])}
			continue
		}

		if table == nil {
			continue
		}

		// @@map("name") overrides the table name, matching Prisma's real
		// table name in the database. Without it, the model name is the
		// fallback, lowercased.
		if m := prismaMapRe.FindStringSubmatch(line); m != nil {
			table.Name = m[1]
			continue
		}

		// Closing brace ends the model.
		if trimmed == "}" {
			flush()
			continue
		}

		if m := prismaFieldRe.FindStringSubmatch(line); m != nil {
			fieldName := m[1]
			fieldType := m[2]
			isOptional := m[3] == "?"
			isList := m[4] == "[]"
			attrs := strings.TrimSpace(m[5])

			// A field whose type is another model becomes a relationship.
			// The optional marker ? and list marker [] both matter: ? means
			// zero-or-one (many_to_one), [] means zero-or-many (one_to_many).
			if target, ok := modelTable[fieldType]; ok {
				relType := "many_to_one"
				if isList {
					relType = "one_to_many"
				}
				addRelationship(table, target, relType)
				// Skip adding a column for relationship fields -- they are
				// associations, not scalar columns. The foreign key column
				// is implicit in Prisma's relation syntax.
				continue
			}

			col := schema.Column{
				Name: fieldName,
				Type: fieldType,
			}

			if isOptional {
				col.Nullable = boolPtr(true)
			}

			if prismaIdRe.MatchString(attrs) {
				col.PrimaryKey = true
			}
			if prismaUniqueRe.MatchString(attrs) {
				col.Unique = true
			}
			if prismaDefaultRe.MatchString(attrs) {
				// Use balancedArgs to extract the default value, handling
				// nested parens like @default(autoincrement()).
				idx := strings.Index(attrs, "@default(")
				if idx >= 0 {
					args, ok := balancedArgs(attrs[idx+len("@default(")-1:])
					if ok {
						col.Default = strings.TrimSpace(args)
					}
				}
			}

			table.Columns = append(table.Columns, col)
		}
	}

	flush()
	return tables, scanner.Err()
}
