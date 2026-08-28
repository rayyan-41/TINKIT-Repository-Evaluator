package adapters

import (
	"os"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// extractSQLDDLTables reads a .sql file and returns every table its CREATE
// TABLE statements declare.
//
// A raw-JDBC, database/sql, or migration-driven repository never touches an
// ORM, so the extractors above it in this file never run against it -- the
// schema exists only as DDL. Reporting `database: not_applicable` on such a
// repo was technically true and useless: the ten tables were sitting in
// db-init/01-init.sql the whole time. This is the second schema source
// (design doc §7.5's applicability model treats ORM introspection and DDL
// parsing as alternative paths to the same `database` category, not a
// replacement for one another).
func extractSQLDDLTables(path string) ([]schema.Table, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cleaned := stripSQLComments(string(content))

	var tables []schema.Table
	for _, m := range createTableRe.FindAllStringSubmatchIndex(cleaned, -1) {
		rest := cleaned[m[1]:]

		name, consumed, ok := parseTableName(rest)
		if !ok {
			continue
		}

		afterName := strings.TrimLeft(rest[consumed:], " \t\r\n")
		if len(afterName) == 0 || afterName[0] != '(' {
			// CREATE TABLE ... AS SELECT and similar column-less forms have no
			// paren-delimited column list to parse; skip rather than guess.
			continue
		}

		columnList, ok := balancedArgs(afterName)
		if !ok {
			// An unbalanced statement is a truncated file or a construct this
			// parser does not understand -- report nothing for it rather than
			// a table with whatever columns happened to parse before the
			// paren tracking gave up.
			continue
		}

		tables = append(tables, buildTableFromDDL(name, columnList))
	}

	// pg_dump and Rails db/structure.sql put every foreign key in an ALTER
	// TABLE ... ADD CONSTRAINT ... FOREIGN KEY ... REFERENCES statement, not
	// inside the CREATE TABLE body. Without this second pass, those tables
	// appear with full columns and zero relationships -- an affirmative-looking
	// absence that a reader cannot distinguish from "no foreign keys exist."
	applyAlterTableFKs(cleaned, tables)

	return tables, nil
}

// createTableRe finds every "CREATE TABLE" (optionally "IF NOT EXISTS")
// header, case-insensitively, per requirement 2. \b keeps it from matching
// inside a longer identifier such as "RECREATE TABLETOP".
var createTableRe = regexp.MustCompile(`(?is)\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?`)

// alterTableFKRe finds ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY ...
// REFERENCES statements. The constraint name is optional (many pg_dump outputs
// omit it), so it is captured in a non-capturing group. The capturing groups
// are: (1) source table, (2) local column list, (3) referenced table+column
// (passed to splitReference for the same fold the CREATE TABLE path uses).
// The source table capture is anchored before ADD to prevent the greedy \S+
// from consuming the constraint name when CONSTRAINT is present.
var alterTableFKRe = regexp.MustCompile(`(?is)` +
	`\balter\s+table\s+` +
	`(\S+?)\s+` + // (1) source table — non-greedy, bounded by the next keyword
	`add\s+(?:constraint\s+\S+\s+)?` + // ADD [CONSTRAINT name]
	`foreign\s+key\s*\(([^)]+)\)\s*` + // (2) local column list
	`references\s+(\S+\([^)]*\)|\S+)`) // (3) target — "t(c)" or plain "t"

// applyAlterTableFKs matches every ALTER TABLE ... FOREIGN KEY ... REFERENCES
// in cleaned and attaches the relationship to the matching table in tables.
// The source table name is resolved the same way parseTableName does (rightmost
// component of a schema-qualified identifier, lower-folded), so a public.orders
// in the ALTER matches the "orders" emitted by CREATE TABLE public.orders.
func applyAlterTableFKs(cleaned string, tables []schema.Table) {
	for _, m := range alterTableFKRe.FindAllStringSubmatchIndex(cleaned, -1) {
		srcName := rightmostQualifiedIdent(cleaned[m[2]:m[3]])
		refTarget := strings.TrimSpace(cleaned[m[6]:m[7]])

		refTable, _ := splitReference(refTarget)
		if refTable == "" {
			continue
		}

		for i := range tables {
			if strings.EqualFold(tables[i].Name, srcName) {
				addRelationship(&tables[i], refTable, "many_to_one")
				break
			}
		}
	}
}

// stripSQLComments removes -- line comments and /* */ block comments while
// leaving string and quoted-identifier literals untouched, so a DEFAULT
// '-- not a comment' or a column named "/* not a comment */" survives intact.
// It replaces each comment with a single space rather than deleting it
// outright, so "foo/* x */bar" does not collapse into the single identifier
// "foobar".
func stripSQLComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		switch {
		case c == '\'' || c == '"':
			quote := c
			b.WriteByte(c)
			i++
			for i < n {
				b.WriteByte(src[i])
				if src[i] == quote {
					i++
					// A doubled quote ('' or "") is SQL's escape for a
					// literal quote inside the string/identifier, not the
					// terminator.
					if i < n && src[i] == quote {
						b.WriteByte(src[i])
						i++
						continue
					}
					break
				}
				i++
			}
		case c == '-' && i+1 < n && src[i+1] == '-':
			for i < n && src[i] != '\n' {
				i++
			}
			// The newline itself (if any) is preserved by the outer loop on
			// its next iteration; it is not part of the comment.
		case c == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// parseTableName reads the (possibly schema-qualified, possibly quoted) name
// immediately following a CREATE TABLE header and returns how many bytes of
// rest it consumed. schema.table and "schema"."table" both resolve to the
// rightmost component via rightmostQualifiedIdent -- schema.TableSchema has
// nowhere to record a schema, and the table name is what every downstream
// consumer (reconciliation hypotheses, foreign keys) actually references.
func parseTableName(rest string) (name string, consumed int, ok bool) {
	i := skipSQLSpace(rest, 0)
	start := i

	_, adv, identOK := scanSQLIdent(rest[i:])
	if !identOK {
		return "", 0, false
	}
	i += adv

	j := skipSQLSpace(rest, i)
	if j < len(rest) && rest[j] == '.' {
		j = skipSQLSpace(rest, j+1)
		_, adv2, ok2 := scanSQLIdent(rest[j:])
		if ok2 {
			i = j + adv2
		}
	}

	return rightmostQualifiedIdent(rest[start:i]), i, true
}

// rightmostQualifiedIdent resolves a possibly schema-qualified identifier --
// schema.table, "schema"."table", schema."table" -- to its rightmost
// component. Used for both a CREATE TABLE's own name and a REFERENCES
// target: a table declared `CREATE TABLE public.customers` is emitted as
// table "customers" (see parseTableName), so a foreign key written
// `REFERENCES public.customers(id)` has to fold the same way, or the
// resulting ForeignKey string ("public.customers.id") can never match any
// table this parser emits.
func rightmostQualifiedIdent(s string) string {
	s = strings.TrimSpace(s)
	ident, adv, ok := scanSQLIdent(s)
	if !ok {
		// Not parseable as an identifier at all; fall back to the plain
		// lower-fold every other unquoted identifier gets rather than
		// dropping the value entirely.
		return strings.ToLower(s)
	}
	name := ident
	i := adv
	for {
		j := skipSQLSpace(s, i)
		if j >= len(s) || s[j] != '.' {
			break
		}
		j = skipSQLSpace(s, j+1)
		ident2, adv2, ok2 := scanSQLIdent(s[j:])
		if !ok2 {
			break
		}
		name = ident2
		i = j + adv2
	}
	return name
}

func skipSQLSpace(s string, i int) int {
	for i < len(s) {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

// scanSQLIdent reads one identifier from the start of s: a double-quoted
// identifier (with "" as an escaped quote) or a plain identifier. Postgres
// folds unquoted identifiers to lowercase and leaves quoted ones exactly as
// written, per the SQL standard; matching that means a table-level
// PRIMARY KEY ("Id") lines up with a column declared "Id" regardless of how
// either was cased in the source.
func scanSQLIdent(s string) (ident string, consumed int, ok bool) {
	if len(s) == 0 {
		return "", 0, false
	}
	if s[0] == '"' {
		var b strings.Builder
		i := 1
		for i < len(s) {
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					b.WriteByte('"')
					i += 2
					continue
				}
				return b.String(), i + 1, true
			}
			b.WriteByte(s[i])
			i++
		}
		return "", 0, false // unterminated quote
	}

	if !isIdentStartByte(s[0]) {
		return "", 0, false
	}
	i := 0
	for i < len(s) && isIdentByte(s[i]) {
		i++
	}
	return strings.ToLower(s[:i]), i, true
}

func isIdentStartByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStartByte(c) || (c >= '0' && c <= '9') || c == '$'
}

// buildTableFromDDL turns the text inside a CREATE TABLE's outer parens into
// a schema.Table. Columns and table-level constraints are both top-level
// items in that comma list, split with splitArgs -- reused from the Python
// extractors above because "don't split inside nested parens or quotes" is
// exactly the same problem there as it is in `PRIMARY KEY (a, b)` or
// `DEFAULT (0 + (1 * 2))`.
func buildTableFromDDL(name, columnList string) schema.Table {
	table := schema.Table{Name: name}

	type tableConstraint struct {
		unique bool // false = PRIMARY KEY, true = UNIQUE
		cols   []string
	}
	var constraints []tableConstraint

	for _, part := range splitArgs(columnList) {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}

		if kind, cols, refTableName, _, isConstraint := parseTableConstraint(trimmed); isConstraint {
			switch kind {
			case "primary_key":
				constraints = append(constraints, tableConstraint{unique: false, cols: cols})
			case "unique":
				constraints = append(constraints, tableConstraint{unique: true, cols: cols})
			case "foreign_key":
				// pg_dump and Rails db/structure.sql emit table-level
				// FOREIGN KEY (col) REFERENCES target(col) far more often
				// than column-level REFERENCES; before this path was wired
				// through, those relationships were silently discarded and
				// a repo with full tables/columns looked like it had no
				// foreign keys at all.
				if refTableName != "" {
					addRelationship(&table, refTableName, "many_to_one")
				}
			}
			continue
		}

		if col, isColumn := parseColumnDef(&table, trimmed); isColumn {
			table.Columns = append(table.Columns, col)
		}
	}

	// Table-level constraints are applied back onto the columns they name
	// after every column has been parsed, in declaration order -- matching
	// AGENTS.md §2.1 determinism, since applying them during the first pass
	// would depend on whether the constraint clause happened to appear before
	// or after the column it refers to.
	for _, c := range constraints {
		for _, colName := range c.cols {
			for i := range table.Columns {
				if strings.EqualFold(table.Columns[i].Name, colName) {
					if c.unique {
						table.Columns[i].Unique = true
					} else {
						table.Columns[i].PrimaryKey = true
					}
					break
				}
			}
		}
	}

	return table
}

// tableConstraintKeywords are the column-list items that name a table-level
// constraint rather than a column, so a definition like
// `PRIMARY KEY (a, b)` is never parsed as a column named "primary".
var tableConstraintKeywords = []string{"PRIMARY KEY", "UNIQUE", "FOREIGN KEY", "CHECK", "EXCLUDE"}

// parseTableConstraint recognizes a table-level constraint clause and, for
// PRIMARY KEY / UNIQUE, extracts the column names it applies to. For FOREIGN
// KEY, it extracts the referenced table so buildTableFromDDL can record the
// relationship -- the same path column-level REFERENCES already uses.
// refTableName is the bare table name (for addRelationship) while fkTarget is
// "table.column" when a column is present (matching the foreign_key string
// format column-level REFERENCES uses).
func parseTableConstraint(trimmed string) (kind string, cols []string, refTableName string, fkTarget string, ok bool) {
	toks := tokenizeSQL(trimmed)
	if len(toks) == 0 {
		return "", nil, "", "", false
	}

	i := 0
	if strings.EqualFold(toks[0], "CONSTRAINT") {
		// CONSTRAINT <name> PRIMARY KEY (...) names the constraint before
		// stating it; the name itself carries nothing schema.Column can hold.
		i = 2
	}
	if i >= len(toks) {
		return "", nil, "", "", false
	}

	switch strings.ToUpper(toks[i]) {
	case "PRIMARY":
		if i+1 < len(toks) && strings.EqualFold(toks[i+1], "KEY") {
			var cols []string
			if i+2 < len(toks) {
				cols = colsFromParenToken(toks[i+2])
			}
			return "primary_key", cols, "", "", true
		}
		return "", nil, "", "", false
	case "UNIQUE":
		var cols []string
		if i+1 < len(toks) {
			cols = colsFromParenToken(toks[i+1])
		}
		return "unique", cols, "", "", true
	case "FOREIGN":
		// FOREIGN KEY (local_col) REFERENCES target(target_col) -- extract
		// the REFERENCES target so the relationship can be recorded on the
		// table, matching how column-level REFERENCES already works.
		if i+1 < len(toks) && strings.EqualFold(toks[i+1], "KEY") {
			// toks[i+2] is "(local_col)"; toks[i+3] is "REFERENCES"
			if i+3 < len(toks) && strings.EqualFold(toks[i+3], "REFERENCES") && i+4 < len(toks) {
				rt, rc := splitReference(toks[i+4])
				if rt != "" {
					refTableName = rt
					if rc != "" {
						fkTarget = rt + "." + rc
					} else {
						fkTarget = rt
					}
				}
			}
			return "foreign_key", nil, refTableName, fkTarget, true
		}
		return "", nil, "", "", false
	case "CHECK", "EXCLUDE":
		return "other", nil, "", "", true
	}
	return "", nil, "", "", false
}

// colsFromParenToken extracts the comma-separated column names out of a
// single "(a, b, c)" token, as produced by tokenizeSQL (which keeps a
// parenthesized group intact as one token).
func colsFromParenToken(tok string) []string {
	tok = strings.TrimSpace(tok)
	if !strings.HasPrefix(tok, "(") || !strings.HasSuffix(tok, ")") {
		return nil
	}
	var cols []string
	for _, p := range splitArgs(tok[1 : len(tok)-1]) {
		if ident := unquoteSQLIdent(strings.TrimSpace(p)); ident != "" {
			cols = append(cols, ident)
		}
	}
	return cols
}

// parseColumnDef parses one item of the column list as `name type
// [constraints...]`. table is threaded through only so a REFERENCES
// constraint can record a Relationship on it, matching how the ORM
// extractors above associate foreign keys with the owning table.
func parseColumnDef(table *schema.Table, trimmed string) (schema.Column, bool) {
	toks := tokenizeSQL(trimmed)
	if len(toks) < 2 {
		return schema.Column{}, false
	}

	name := unquoteSQLIdent(toks[0])
	if name == "" {
		return schema.Column{}, false
	}

	typeParts := []string{toks[1]}
	i := 2
	for i < len(toks) {
		// A parameter list separated from the type name by whitespace
		// ("NUMERIC (10,2)", valid and commonly hand-formatted) is still
		// part of the type: tokenizeSQL cannot see the space is
		// insignificant here, so it comes back as its own "(10,2)" token
		// rather than fused onto "NUMERIC". Folding it onto the previous
		// type part rather than discarding it (the old default: i++
		// branch below) is what keeps `price NUMERIC (10,2)` from losing
		// its precision/scale.
		if strings.HasPrefix(toks[i], "(") {
			typeParts[len(typeParts)-1] += toks[i]
			i++
			continue
		}
		if isTypeContinuationWord(toks[i]) {
			typeParts = append(typeParts, toks[i])
			i++
			continue
		}
		break
	}
	col := schema.Column{Name: name, Type: strings.Join(typeParts, " ")}

	for i < len(toks) {
		switch strings.ToUpper(toks[i]) {
		case "PRIMARY":
			if i+1 < len(toks) && strings.EqualFold(toks[i+1], "KEY") {
				col.PrimaryKey = true
				i += 2
				continue
			}
			i++
		case "UNIQUE":
			col.Unique = true
			i++
		case "NOT":
			if i+1 < len(toks) && strings.EqualFold(toks[i+1], "NULL") {
				notNull := false
				col.Nullable = &notNull
				i += 2
				continue
			}
			i++
		case "NULL":
			nullable := true
			col.Nullable = &nullable
			i++
		case "DEFAULT":
			i++
			// The expression as written, not evaluated -- schema.Column's
			// own doc comment makes the same call for the ORM path
			// ("datetime.utcnow" is a callable, not a timestamp). It is not
			// always one token, though: DEFAULT 1 + 1 is three. Consume
			// every token up to the next recognized column-constraint
			// keyword (or the end of this column definition) rather than
			// just the first, which used to turn "1 + 1" into "1" with
			// "+ 1" silently dropped.
			start := i
			for i < len(toks) && !isColumnConstraintKeyword(toks[i]) {
				i++
			}
			if i > start {
				col.Default = strings.Join(toks[start:i], " ")
			}
		case "REFERENCES":
			i++
			if i < len(toks) {
				refTok := toks[i]
				// tokenizeSQL splits "a (id)" into ["a", "(id)"] because
				// whitespace is a token boundary; the old code only looked at
				// toks[i] and missed the column when it landed in toks[i+1].
				// If the next token is a parenthesized column list, join them
				// so splitReference sees "a(id)" as a single unit.
				if i+1 < len(toks) && strings.HasPrefix(toks[i+1], "(") {
					refTok += toks[i+1]
					i++
				}
				refTable, refCol := splitReference(refTok)
				if refTable != "" {
					if refCol != "" {
						col.ForeignKey = refTable + "." + refCol
					} else {
						col.ForeignKey = refTable
					}
					addRelationship(table, refTable, "many_to_one")
				}
				i++
			}
		case "CONSTRAINT", "COLLATE":
			// Skip the keyword and the single name/expression token after it;
			// what it names (PRIMARY KEY, UNIQUE, ...) is a separate token
			// this loop still sees on the next iteration.
			i++
			if i < len(toks) {
				i++
			}
		case "CHECK":
			// The check expression parenthesizes as a single token (tracked
			// by tokenizeSQL's depth counter); skip it as a unit rather than
			// walking into it, since a comparison inside it (e.g. "> 0") is
			// not itself a column constraint keyword.
			i++
			if i < len(toks) {
				i++
			}
		default:
			i++
		}
	}

	return col, true
}

// isTypeContinuationWord reports whether a token extends a multi-word type
// name (DOUBLE PRECISION, TIMESTAMP WITHOUT TIME ZONE, CHARACTER VARYING(n))
// rather than starting a constraint. Constraint keywords (PRIMARY, NOT,
// DEFAULT, ...) are deliberately absent from this list.
//
// The comparison is against the token's base word -- the part before any
// attached "(...)" -- and not the whole token, because tokenizeSQL keeps
// "VARYING(50)" as one token: comparing that token's full text against the
// bare word "VARYING" never matched, so CHARACTER VARYING(50) parsed as
// type "CHARACTER" with "VARYING(50)" silently discarded as an unrecognized
// constraint token.
func isTypeContinuationWord(tok string) bool {
	base := tok
	if idx := strings.IndexByte(tok, '('); idx >= 0 {
		base = tok[:idx]
	}
	switch strings.ToUpper(base) {
	case "PRECISION", "VARYING", "ZONE", "WITH", "WITHOUT", "TIME":
		return true
	}
	return false
}

// isColumnConstraintKeyword reports whether tok starts a new column-level
// constraint clause, and so ends whatever the previous clause (DEFAULT's
// expression, in particular) was still consuming.
func isColumnConstraintKeyword(tok string) bool {
	switch strings.ToUpper(tok) {
	case "PRIMARY", "UNIQUE", "NOT", "NULL", "REFERENCES", "CHECK", "CONSTRAINT", "COLLATE":
		return true
	}
	return false
}

// splitReference splits a REFERENCES target token -- "table(col)" or plain
// "table", either possibly schema-qualified -- into the table name and, if
// present, the column name. The table half goes through
// rightmostQualifiedIdent, the same fold parseTableName applies, so
// `REFERENCES public.customers(id)` resolves to table "customers" and can
// match a table this parser actually emits.
func splitReference(tok string) (table, col string) {
	idx := strings.IndexByte(tok, '(')
	if idx < 0 {
		return rightmostQualifiedIdent(tok), ""
	}
	table = rightmostQualifiedIdent(strings.TrimSpace(tok[:idx]))
	rest := tok[idx:]
	if !strings.HasSuffix(rest, ")") {
		return table, ""
	}
	parts := splitArgs(rest[1 : len(rest)-1])
	if len(parts) == 0 {
		return table, ""
	}
	return table, unquoteSQLIdent(strings.TrimSpace(parts[0]))
}

// unquoteSQLIdent strips surrounding double quotes and collapses the ""
// escape, or lowercases a plain identifier the same way scanSQLIdent does --
// so a table-level PRIMARY KEY (transaction_id) matches a column declared
// with different quoting.
func unquoteSQLIdent(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
	}
	return strings.ToLower(s)
}

// tokenizeSQL splits s into whitespace-separated tokens, treating a
// parenthesized or bracketed group -- however deep -- and a quoted string or
// identifier as one token apiece. This is splitArgs's sibling: same depth and
// quote tracking, but splitting on whitespace instead of commas, which is
// what turns "standardized_ledger(transaction_id)" into a single REFERENCES
// target instead of being cut at the comma if there were more than one
// referenced column.
func tokenizeSQL(s string) []string {
	var tokens []string
	var b strings.Builder
	depth := 0
	var quote byte

	flush := func() {
		if b.Len() > 0 {
			tokens = append(tokens, b.String())
			b.Reset()
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		switch {
		case c == '\'' || c == '"':
			quote = c
			b.WriteByte(c)
		case c == '(' || c == '[':
			depth++
			b.WriteByte(c)
		case c == ')' || c == ']':
			depth--
			b.WriteByte(c)
		case depth == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r'):
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return tokens
}
