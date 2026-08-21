package adapters

import (
	"bufio"
	"os"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// JPA support exists because the database category reported succeeded_empty on
// every JVM repository. The check stage detects Hibernate and reports `db`
// applicable, the adapter then read the .java files with a parser built for
// Python indentation and matched nothing, and the result -- "it ran and found
// no tables" -- was indistinguishable from a repo with no persistence layer.
//
// Java is brace-delimited rather than indentation-delimited, and its schema
// lives in annotations above field declarations rather than in the assignment
// itself, so it gets its own scanner rather than more cases in the Python one.
var (
	jpaEntityRe = regexp.MustCompile(`^\s*@Entity\b`)
	jpaTableRe  = regexp.MustCompile(`@Table\s*\(\s*(?:name\s*=\s*)?"([^"]+)"`)
	jpaClassRe  = regexp.MustCompile(`^\s*(?:public\s+|final\s+|abstract\s+)*class\s+(\w+)`)

	jpaColumnRe     = regexp.MustCompile(`@Column\s*\(([^)]*)\)`)
	jpaJoinColumnRe = regexp.MustCompile(`@JoinColumn\s*\(([^)]*)\)`)
	jpaRelationRe   = regexp.MustCompile(`@(ManyToOne|OneToMany|OneToOne|ManyToMany)\b`)
	jpaNameAttrRe   = regexp.MustCompile(`name\s*=\s*"([^"]+)"`)

	jpaUniqueAttrRe   = regexp.MustCompile(`unique\s*=\s*(true|false)`)
	jpaNullableAttrRe = regexp.MustCompile(`nullable\s*=\s*(true|false)`)

	// A field declaration: an access modifier, a type that may be generic, and
	// a name, ending at `;` or an initializer. Methods are excluded by the
	// absence of a parenthesis before the terminator.
	jpaFieldRe = regexp.MustCompile(`^\s*(?:public|protected|private)\s+(?:static\s+|final\s+|transient\s+|volatile\s+)*([\w.]+(?:<[^>]+>)?(?:\[\])?)\s+(\w+)\s*(?:=\s*([^;]+?))?\s*;`)
)

// jpaFieldAnnotations accumulates the annotations sitting above a field, which
// in Java is where the column's type, name and constraints are declared.
type jpaFieldAnnotations struct {
	isID         bool
	columnName   string
	unique       bool
	nullable     *bool
	relationKind string
	joinColumn   string
}

func (a *jpaFieldAnnotations) reset() { *a = jpaFieldAnnotations{} }

// extractJPATables reads @Entity classes out of one .java file.
func extractJPATables(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		tables []schema.Table
		table  *schema.Table
		// depth tracks braces so a nested class or method body does not end
		// the entity, and the entity ends exactly where its own brace closes.
		depth        int
		entityDepth  int
		pendingEnt   bool
		pendingTable string
		ann          jpaFieldAnnotations
	)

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

		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") {
			continue
		}

		if jpaEntityRe.MatchString(line) {
			pendingEnt = true
		}
		if m := jpaTableRe.FindStringSubmatch(line); m != nil && table == nil {
			pendingTable = m[1]
		}

		if m := jpaClassRe.FindStringSubmatch(line); m != nil {
			if pendingEnt {
				flush()
				name := pendingTable
				if name == "" {
					// @Table's name always wins: it is the table that exists in
					// the database. Without it, the class name is the fallback.
					name = strings.ToLower(m[1])
				}
				table = &schema.Table{Name: name}
				entityDepth = depth
			}
			pendingEnt = false
			pendingTable = ""
			ann.reset()
		}

		if table != nil {
			collectJPAAnnotations(line, &ann)

			if m := jpaFieldRe.FindStringSubmatch(line); m != nil {
				addJPAColumn(table, m[1], m[2], m[3], &ann)
				ann.reset()
			}
		}

		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if table != nil && depth <= entityDepth {
			flush()
		}
	}

	flush()
	return tables, scanner.Err()
}

func collectJPAAnnotations(line string, ann *jpaFieldAnnotations) {
	if strings.Contains(line, "@Id") {
		ann.isID = true
	}
	if m := jpaRelationRe.FindStringSubmatch(line); m != nil {
		ann.relationKind = jpaRelationType(m[1])
	}
	if m := jpaJoinColumnRe.FindStringSubmatch(line); m != nil {
		if n := jpaNameAttrRe.FindStringSubmatch(m[1]); n != nil {
			ann.joinColumn = n[1]
		}
	}
	if m := jpaColumnRe.FindStringSubmatch(line); m != nil {
		attrs := m[1]
		if n := jpaNameAttrRe.FindStringSubmatch(attrs); n != nil {
			ann.columnName = n[1]
		}
		if m := jpaUniqueAttrRe.FindStringSubmatch(attrs); m != nil {
			ann.unique = m[1] == "true"
		}
		if m := jpaNullableAttrRe.FindStringSubmatch(attrs); m != nil {
			v := m[1] == "true"
			ann.nullable = &v
		}
	}
}

func addJPAColumn(table *schema.Table, javaType, fieldName, defaultExpr string, ann *jpaFieldAnnotations) {
	// A relationship field is an association, not a scalar column. It
	// contributes the relationship and, when it carries a @JoinColumn, the
	// foreign-key column that backs it.
	if ann.relationKind != "" {
		// The target is named by its entity class, not by its table: the
		// target's @Table annotation lives in another file, and guessing that
		// class User maps to table "users" would be inventing a fact. This is
		// the same limitation the Django path documents for its relations.
		addRelationship(table, strings.ToLower(javaType), ann.relationKind)
		if ann.joinColumn != "" {
			table.Columns = append(table.Columns, schema.Column{
				Name:       ann.joinColumn,
				Type:       javaType,
				ForeignKey: strings.ToLower(javaType),
			})
		}
		return
	}

	// A field with no persistence annotation at all is still a persisted
	// property under JPA's default mapping, so it is reported -- but only from
	// inside an @Entity class, which is what the caller guarantees.
	name := ann.columnName
	if name == "" {
		// JPA's default column name is the property name. Hibernate's implicit
		// naming strategy may convert it to snake_case, which is a runtime
		// configuration the source does not state, so the declared name is
		// reported as written rather than guessed at.
		name = fieldName
	}

	col := schema.Column{
		Name:       name,
		Type:       javaType,
		PrimaryKey: ann.isID,
		Unique:     ann.unique,
		Nullable:   ann.nullable,
	}
	if defaultExpr != "" {
		col.Default = strings.TrimSpace(defaultExpr)
	}
	table.Columns = append(table.Columns, col)
}

func jpaRelationType(annotation string) string {
	switch annotation {
	case "ManyToOne":
		return "many_to_one"
	case "OneToMany":
		return "one_to_many"
	case "OneToOne":
		return "one_to_one"
	case "ManyToMany":
		return "many_to_many"
	}
	return ""
}
