package adapters

import (
	"bufio"
	"os"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// ActiveRecord support exists because the database category reported
// succeeded_empty on every Rails repository. The check stage detects
// ActiveRecord and marks `db` applicable, but no extractor existed to parse
// schema.rb or model files, so the adapter returned zero tables.
//
// Rails carries its schema in two complementary sources: db/schema.rb holds
// the real column types (CREATE TABLE equivalents), while app/models/*.rb
// hold the associations (has_many, belongs_to, ...). A single .rb file is
// dispatched by content: schema files carry create_table blocks, model files
// carry class declarations that inherit from ApplicationRecord.
var (
	arCreateTableRe = regexp.MustCompile(`create_table\s+"([^"]+)"`)
	arTableColRe    = regexp.MustCompile(`t\.(\w+)\s+"([^"]+)"(?:\s*,\s*(.*))?`)
	arIndexRe       = regexp.MustCompile(`t\.index\s+\[([^\]]+)\].*unique:\s*true`)

	// A model class: class User < ApplicationRecord (or ActiveRecord::Base).
	arModelRe = regexp.MustCompile(`^\s*class\s+(\w+)\s*<\s*(?:ApplicationRecord|ActiveRecord::Base)`)

	arHasManyRe   = regexp.MustCompile(`has_many\s+:(\w+)`)
	arBelongsToRe = regexp.MustCompile(`belongs_to\s+:(\w+)`)
	arHasOneRe    = regexp.MustCompile(`has_one\s+:(\w+)`)
	arHabtmRe     = regexp.MustCompile(`has_and_belongs_to_many\s+:(\w+)`)
)

// extractActiveRecordTables reads tables from one .rb file. If the file
// contains create_table blocks (schema.rb), it extracts columns. If it
// contains model class declarations, it extracts relationships.
func extractActiveRecordTables(path string) ([]schema.Table, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src := string(content)

	// A schema.rb file carries create_table blocks with column definitions.
	// Prefer it as the source of columns, per the brief.
	if arCreateTableRe.MatchString(src) {
		return extractSchemaRBTables(src), nil
	}

	// A model file carries associations. Parse class declarations.
	return extractARModelTables(path)
}

// extractSchemaRBTables parses create_table blocks out of a schema.rb file.
func extractSchemaRBTables(src string) []schema.Table {
	var tables []schema.Table

	scanner := bufio.NewScanner(strings.NewReader(src))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var table *schema.Table
	// uniqueIndexes collects columns that have a unique index, applied after
	// the create_table block closes so column order is stable (§2.1).
	var uniqueIndexes []string

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if m := arCreateTableRe.FindStringSubmatch(line); m != nil {
			// Flush previous table if any.
			if table != nil {
				applyUniqueIndexes(table, uniqueIndexes)
				if len(table.Columns) > 0 {
					tables = append(tables, *table)
				}
				uniqueIndexes = nil
			}
			table = &schema.Table{Name: m[1]}
			continue
		}

		if table == nil {
			continue
		}

		// End of create_table block.
		if trimmed == "end" {
			applyUniqueIndexes(table, uniqueIndexes)
			if len(table.Columns) > 0 {
				tables = append(tables, *table)
			}
			table = nil
			uniqueIndexes = nil
			continue
		}

		// t.index ["col"], unique: true — record for later application.
		if m := arIndexRe.FindStringSubmatch(line); m != nil {
			for _, col := range strings.Split(m[1], ",") {
				col = strings.TrimSpace(strings.Trim(col, `"' `))
				if col != "" {
					uniqueIndexes = append(uniqueIndexes, col)
				}
			}
			continue
		}

		// t.type "name", options — a column definition.
		if m := arTableColRe.FindStringSubmatch(line); m != nil {
			colType := m[1]
			colName := m[2]
			opts := m[3]

			col := schema.Column{Name: colName, Type: colType}

			if strings.Contains(opts, "null: false") {
				notNull := false
				col.Nullable = &notNull
			}
			if strings.Contains(opts, "null: true") {
				isNull := true
				col.Nullable = &isNull
			}
			if strings.Contains(opts, "default:") {
				// Extract the default value after "default: ".
				if idx := strings.Index(opts, "default:"); idx >= 0 {
					def := strings.TrimSpace(opts[idx+len("default:"):])
					// Trim trailing comma if present.
					def = strings.TrimRight(def, ",")
					col.Default = def
				}
			}

			table.Columns = append(table.Columns, col)
		}
	}

	// Flush if the file had no closing end (malformed but possible).
	if table != nil {
		applyUniqueIndexes(table, uniqueIndexes)
		if len(table.Columns) > 0 {
			tables = append(tables, *table)
		}
	}

	return tables
}

// applyUniqueIndexes marks columns that have a unique index.
func applyUniqueIndexes(table *schema.Table, cols []string) {
	for _, colName := range cols {
		for i := range table.Columns {
			if table.Columns[i].Name == colName {
				table.Columns[i].Unique = true
				break
			}
		}
	}
}

// extractARModelTables reads model class declarations from one .rb file and
// extracts relationships from has_many, belongs_to, has_one, and
// has_and_belongs_to_many declarations.
func extractARModelTables(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var tables []schema.Table
	var table *schema.Table

	flush := func() {
		if table != nil {
			if len(table.Relationships) > 0 {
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

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		if m := arModelRe.FindStringSubmatch(line); m != nil {
			flush()
			table = &schema.Table{Name: strings.ToLower(m[1])}
			continue
		}

		if table == nil {
			continue
		}

		// End of class (Ruby uses "end" to close blocks).
		if trimmed == "end" {
			flush()
			continue
		}

		if m := arHasManyRe.FindStringSubmatch(line); m != nil {
			addRelationship(table, strings.ToLower(m[1]), "one_to_many")
		}
		if m := arBelongsToRe.FindStringSubmatch(line); m != nil {
			addRelationship(table, strings.ToLower(m[1]), "many_to_one")
		}
		if m := arHasOneRe.FindStringSubmatch(line); m != nil {
			addRelationship(table, strings.ToLower(m[1]), "one_to_one")
		}
		if m := arHabtmRe.FindStringSubmatch(line); m != nil {
			addRelationship(table, strings.ToLower(m[1]), "many_to_many")
		}
	}

	flush()
	return tables, scanner.Err()
}
