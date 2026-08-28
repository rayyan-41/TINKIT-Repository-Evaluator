package adapters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// writeSQL writes SQL text to a temp file and returns its path, so each
// subtest can hand extractSQLDDLTables a real file without polluting the
// repository with dozens of tiny fixtures.
func writeSQL(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.sql")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}
	return path
}

func columnByName(t *testing.T, table schema.Table, name string) schema.Column {
	t.Helper()
	for _, c := range table.Columns {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("table %s has no column %q; columns: %+v", table.Name, name, table.Columns)
	return schema.Column{}
}

func tableByName(t *testing.T, tables []schema.Table, name string) schema.Table {
	t.Helper()
	for _, tb := range tables {
		if tb.Name == name {
			return tb
		}
	}
	t.Fatalf("no table %q among %d tables", name, len(tables))
	return schema.Table{}
}

// TestExtractSQLDDLTables_RealFixture is the acceptance test the brief
// requires: internal/adapters/testdata/sql/01-init.sql is an unmodified copy
// of a real 108-line db-init/01-init.sql with 10 CREATE TABLE statements
// (mixing plain and IF NOT EXISTS forms), a CREATE INDEX, an INSERT, foreign
// keys and defaults -- everything requirement 2 lists in one file.
func TestExtractSQLDDLTables_RealFixture(t *testing.T) {
	tables, err := extractSQLDDLTables(filepath.Join("testdata", "sql", "01-init.sql"))
	if err != nil {
		t.Fatalf("extractSQLDDLTables: %v", err)
	}

	if len(tables) != 10 {
		names := make([]string, len(tables))
		for i, tb := range tables {
			names[i] = tb.Name
		}
		t.Fatalf("got %d tables, want 10: %v", len(tables), names)
	}

	// CREATE INDEX and INSERT INTO must not be mistaken for a table, and
	// CREATE EXTENSION must not either -- confirmed by the exact count above
	// rather than just "at least 10".

	// match_hypotheses is the file's own reconciliation-match table: it
	// references both standardized_ledger and standardized_bank, so it is
	// the constrained-nested-FK case the brief calls out by name.
	mh := tableByName(t, tables, "match_hypotheses")
	ledgerCol := columnByName(t, mh, "ledger_id")
	if ledgerCol.ForeignKey != "standardized_ledger.transaction_id" {
		t.Errorf("ledger_id foreign_key = %q, want standardized_ledger.transaction_id", ledgerCol.ForeignKey)
	}
	bankCol := columnByName(t, mh, "bank_id")
	if bankCol.ForeignKey != "standardized_bank.transaction_id" {
		t.Errorf("bank_id foreign_key = %q, want standardized_bank.transaction_id", bankCol.ForeignKey)
	}
	hasRel := func(tb schema.Table, to string) bool {
		for _, r := range tb.Relationships {
			if r.ToTable == to {
				return true
			}
		}
		return false
	}
	if !hasRel(mh, "standardized_ledger") || !hasRel(mh, "standardized_bank") {
		t.Errorf("match_hypotheses relationships = %+v, want edges to standardized_ledger and standardized_bank", mh.Relationships)
	}

	ledger := tableByName(t, tables, "standardized_ledger")
	txID := columnByName(t, ledger, "transaction_id")
	if !txID.PrimaryKey {
		t.Error("standardized_ledger.transaction_id should be primary key")
	}
	if txID.Type != "UUID" {
		t.Errorf("standardized_ledger.transaction_id type = %q, want UUID", txID.Type)
	}
	amount := columnByName(t, ledger, "amount")
	if amount.Type != "DECIMAL(19, 4)" {
		t.Errorf("standardized_ledger.amount type = %q, want DECIMAL(19, 4)", amount.Type)
	}

	// app_user carries a UNIQUE + NOT NULL column and a DEFAULT '' -- both in
	// the same column definition, in that order.
	appUser := tableByName(t, tables, "app_user")
	username := columnByName(t, appUser, "username")
	if !username.Unique {
		t.Error("app_user.username should be unique")
	}
	if username.Nullable == nil || *username.Nullable {
		t.Errorf("app_user.username nullable = %v, want *false", username.Nullable)
	}
	pwHash := columnByName(t, appUser, "password_hash")
	if pwHash.Default != "''" {
		t.Errorf("app_user.password_hash default = %q, want ''''", pwHash.Default)
	}

	// unresolvable_records is the CREATE TABLE IF NOT EXISTS case, and its
	// column list carries trailing -- line comments on the same lines as the
	// columns they document.
	unresolvable := tableByName(t, tables, "unresolvable_records")
	if len(unresolvable.Columns) != 7 {
		t.Errorf("unresolvable_records has %d columns, want 7", len(unresolvable.Columns))
	}
	sealedBy := columnByName(t, unresolvable, "sealed_by")
	if sealedBy.ForeignKey != "app_user.user_id" {
		t.Errorf("unresolvable_records.sealed_by foreign_key = %q, want app_user.user_id", sealedBy.ForeignKey)
	}
	sealedAt := columnByName(t, unresolvable, "sealed_at")
	if sealedAt.Default != "CURRENT_TIMESTAMP" {
		t.Errorf("unresolvable_records.sealed_at default = %q, want CURRENT_TIMESTAMP", sealedAt.Default)
	}

	// financial_dataset's multi-word DOUBLE PRECISION sibling case: the
	// vector(768) parameterised type on standardized_ledger/standardized_bank
	// (a Postgres extension type, requirement 2's parameterised-type case).
	embedding := columnByName(t, ledger, "embedding")
	if embedding.Type != "vector(768)" {
		t.Errorf("standardized_ledger.embedding type = %q, want vector(768)", embedding.Type)
	}

	// DOUBLE PRECISION is the multi-word-type case: it must not truncate to
	// "DOUBLE" with "PRECISION" left dangling as an unrecognized constraint
	// token.
	confidence := columnByName(t, mh, "confidence_score")
	if confidence.Type != "DOUBLE PRECISION" {
		t.Errorf("match_hypotheses.confidence_score type = %q, want DOUBLE PRECISION", confidence.Type)
	}
}

func TestExtractSQLDDLTables_Constructs(t *testing.T) {
	t.Run("case-insensitive create table and if not exists", func(t *testing.T) {
		path := writeSQL(t, `create table if not exists widgets (
			id INT PRIMARY KEY
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(tables) != 1 || tables[0].Name != "widgets" {
			t.Fatalf("got %+v", tables)
		}
	})

	t.Run("quoted and schema-qualified names", func(t *testing.T) {
		path := writeSQL(t, `
			CREATE TABLE "Orders" (id INT);
			CREATE TABLE public.customers (id INT);
			CREATE TABLE public."Line Items" (id INT);
		`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(tables) != 3 {
			t.Fatalf("got %d tables, want 3: %+v", len(tables), tables)
		}
		// A quoted identifier keeps its case exactly as written.
		if tables[0].Name != "Orders" {
			t.Errorf("tables[0].Name = %q, want Orders", tables[0].Name)
		}
		// An unquoted, schema-qualified name resolves to its rightmost,
		// lower-folded component -- "public" is not a table.
		if tables[1].Name != "customers" {
			t.Errorf("tables[1].Name = %q, want customers", tables[1].Name)
		}
		if tables[2].Name != "Line Items" {
			t.Errorf("tables[2].Name = %q, want %q", tables[2].Name, "Line Items")
		}
	})

	t.Run("table level primary key and unique applied back to columns", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE composite (
			tenant_id INT,
			widget_id INT,
			sku TEXT,
			PRIMARY KEY (tenant_id, widget_id),
			UNIQUE (sku)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "composite")
		if !columnByName(t, tb, "tenant_id").PrimaryKey {
			t.Error("tenant_id should be primary key via table-level constraint")
		}
		if !columnByName(t, tb, "widget_id").PrimaryKey {
			t.Error("widget_id should be primary key via table-level constraint")
		}
		if !columnByName(t, tb, "sku").Unique {
			t.Error("sku should be unique via table-level constraint")
		}
	})

	t.Run("nested parens in type and default do not truncate the column list", func(t *testing.T) {
		// price's DEFAULT expression nests a paren inside a paren; if the
		// column-list splitter stopped at the first ")" it would cut the
		// statement off mid-expression and drop every column after price.
		path := writeSQL(t, `CREATE TABLE priced (
			id INT PRIMARY KEY,
			price NUMERIC(10,2) DEFAULT (0 + (1 * 2)),
			label TEXT
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "priced")
		if len(tb.Columns) != 3 {
			t.Fatalf("got %d columns, want 3 (nested parens truncated the list): %+v", len(tb.Columns), tb.Columns)
		}
		price := columnByName(t, tb, "price")
		if price.Type != "NUMERIC(10,2)" {
			t.Errorf("price type = %q, want NUMERIC(10,2)", price.Type)
		}
		if price.Default != "(0 + (1 * 2))" {
			t.Errorf("price default = %q, want (0 + (1 * 2))", price.Default)
		}
		if columnByName(t, tb, "label").Type != "TEXT" {
			t.Error("label column lost or wrong type -- column list was likely truncated")
		}
	})

	t.Run("line and block comments are stripped", func(t *testing.T) {
		path := writeSQL(t, `
			-- This whole table is scaffolding.
			CREATE TABLE /* inline note */ commented (
				id INT PRIMARY KEY, -- the identifier
				/* multi
				   line */
				name TEXT -- trailing comment, no comma after
			);
			-- CREATE TABLE ghost (id INT); -- commented out, must not appear
		`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(tables) != 1 {
			t.Fatalf("got %d tables, want 1 (a commented-out CREATE TABLE must not parse): %+v", len(tables), tables)
		}
		tb := tables[0]
		if tb.Name != "commented" {
			t.Errorf("table name = %q, want commented", tb.Name)
		}
		if len(tb.Columns) != 2 {
			t.Fatalf("got %d columns, want 2: %+v", len(tb.Columns), tb.Columns)
		}
	})

	t.Run("no CREATE TABLE yields no tables", func(t *testing.T) {
		path := writeSQL(t, `
			-- just some seed data and a query, no schema here
			SELECT * FROM widgets WHERE id = 1;
			INSERT INTO widgets (id, name) VALUES (1, 'a');
		`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(tables) != 0 {
			t.Errorf("got %d tables, want 0: %+v", len(tables), tables)
		}
	})

	t.Run("deterministic order across repeated runs", func(t *testing.T) {
		path := writeSQL(t, `
			CREATE TABLE zeta (id INT, PRIMARY KEY (id));
			CREATE TABLE alpha (id INT, name TEXT, email TEXT);
		`)
		first, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			again, err := extractSQLDDLTables(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(again) != len(first) {
				t.Fatalf("run %d: table count %d != %d", i, len(again), len(first))
			}
			for j := range first {
				if again[j].Name != first[j].Name {
					t.Fatalf("run %d: table[%d] = %q, want %q (source order, not alphabetical or map order)", i, j, again[j].Name, first[j].Name)
				}
			}
		}
		// Source order, not alphabetical: zeta is declared first.
		if first[0].Name != "zeta" || first[1].Name != "alpha" {
			t.Errorf("tables = [%s, %s], want [zeta, alpha] (declaration order)", first[0].Name, first[1].Name)
		}
	})
}

// TestExtractSQLDDLTables_FixRound1Regressions covers four silent-data-loss
// bugs found in fix round 1 review of commit c93e590. Every fixture here is
// deliberately shaped to avoid the earlier tests' blind spots: a
// continuation word carrying its own parameter, a type's parameter list
// separated by whitespace, a multi-token DEFAULT expression, and a
// schema-qualified REFERENCES target -- none of which the original
// 01-init.sql fixture or the construct tests above happened to exercise.
func TestExtractSQLDDLTables_FixRound1Regressions(t *testing.T) {
	t.Run("multi-word type whose continuation word carries its own parameter", func(t *testing.T) {
		// VARYING(50) is one token (tokenizeSQL fuses an identifier onto an
		// adjacent, unspaced "("); isTypeContinuationWord used to compare
		// that whole token against the bare word "VARYING" and never match,
		// so CHARACTER VARYING(50) parsed as type "CHARACTER" with
		// "VARYING(50)" dropped as an unrecognized constraint token.
		path := writeSQL(t, `CREATE TABLE labels (
			id INT PRIMARY KEY,
			code CHARACTER VARYING(50) NOT NULL
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "labels")
		code := columnByName(t, tb, "code")
		if code.Type != "CHARACTER VARYING(50)" {
			t.Errorf("code type = %q, want %q", code.Type, "CHARACTER VARYING(50)")
		}
		if code.Nullable == nil || *code.Nullable {
			t.Errorf("code nullable = %v, want *false (NOT NULL must still parse after the type)", code.Nullable)
		}
	})

	t.Run("space before the parameter list does not truncate the type", func(t *testing.T) {
		// "NUMERIC (10,2)" -- a space between the type name and its
		// parameter list -- is valid SQL. tokenizeSQL cannot know the space
		// is insignificant, so it produced two tokens, "NUMERIC" and
		// "(10,2)"; the second fell into parseColumnDef's default: i++
		// branch and was discarded, leaving Type == "NUMERIC" with no
		// precision or scale.
		path := writeSQL(t, `CREATE TABLE priced2 (
			id INT PRIMARY KEY,
			price NUMERIC (10,2) NOT NULL
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "priced2")
		price := columnByName(t, tb, "price")
		if price.Type != "NUMERIC(10,2)" {
			t.Errorf("price type = %q, want %q", price.Type, "NUMERIC(10,2)")
		}
		if price.Nullable == nil || *price.Nullable {
			t.Error("price nullable = not-false; NOT NULL was lost along with the orphaned (10,2) token")
		}
	})

	t.Run("DEFAULT expression spanning more than one token", func(t *testing.T) {
		// DEFAULT captured exactly toks[i] and advanced by one. Every
		// DEFAULT in 01-init.sql is either a single bare token
		// (CURRENT_TIMESTAMP, '') or fully parenthesized (so it tokenizes as
		// one unit); an unparenthesized multi-token expression like
		// "1 + 1" was never exercised, and used to come back as "1" with
		// "+ 1" silently dropped.
		path := writeSQL(t, `CREATE TABLE totals (
			id INT PRIMARY KEY,
			base_plus_one INT DEFAULT 1 + 1,
			label TEXT
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "totals")
		if len(tb.Columns) != 3 {
			t.Fatalf("got %d columns, want 3: %+v", len(tb.Columns), tb.Columns)
		}
		col := columnByName(t, tb, "base_plus_one")
		if col.Default != "1 + 1" {
			t.Errorf("base_plus_one default = %q, want %q", col.Default, "1 + 1")
		}
		// The column after the multi-token DEFAULT must still parse: a
		// version that consumed only "1" would leave "+ 1" as orphaned
		// tokens that could desynchronize everything after it.
		if columnByName(t, tb, "label").Type != "TEXT" {
			t.Error("label lost or mis-typed -- DEFAULT's multi-token expression desynchronized the rest of the column")
		}
	})

	t.Run("schema-qualified REFERENCES target normalises the same way the table name does", func(t *testing.T) {
		// CREATE TABLE public.customers is emitted as table "customers"
		// (parseTableName strips the schema). REFERENCES public.customers(id)
		// used to skip that same fold, producing ForeignKey ==
		// "public.customers.id" -- a string that can never match any table
		// name this parser actually emits.
		path := writeSQL(t, `
			CREATE TABLE public.customers (
				id INT PRIMARY KEY
			);
			CREATE TABLE public.orders (
				id INT PRIMARY KEY,
				customer_id INT REFERENCES public.customers(id)
			);
		`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		orders := tableByName(t, tables, "orders")
		fk := columnByName(t, orders, "customer_id")
		if fk.ForeignKey != "customers.id" {
			t.Errorf("customer_id foreign_key = %q, want %q", fk.ForeignKey, "customers.id")
		}
		found := false
		for _, r := range orders.Relationships {
			if r.ToTable == "customers" {
				found = true
			}
		}
		if !found {
			t.Errorf("orders.relationships = %+v, want an edge to customers (not public.customers)", orders.Relationships)
		}
	})
}

// TestExtractSQLDDLTables_Minors covers the reviewer's lower-priority gaps:
// table-level FOREIGN KEY/CHECK/EXCLUDE recognition, CONSTRAINT <name>
// PRIMARY KEY, and a string literal containing "--" surviving comment
// stripping.
func TestExtractSQLDDLTables_Minors(t *testing.T) {
	t.Run("table-level FOREIGN KEY, CHECK and EXCLUDE do not become phantom columns", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE line_items (
			id INT PRIMARY KEY,
			order_id INT,
			quantity INT,
			FOREIGN KEY (order_id) REFERENCES orders(id),
			CHECK (quantity > 0),
			EXCLUDE (order_id WITH =)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "line_items")
		if len(tb.Columns) != 3 {
			names := make([]string, len(tb.Columns))
			for i, c := range tb.Columns {
				names[i] = c.Name
			}
			t.Fatalf("got %d columns, want 3 (id, order_id, quantity): %v", len(tb.Columns), names)
		}
	})

	t.Run("CONSTRAINT name PRIMARY KEY applies to the named column", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE named_pk (
			tenant_id INT,
			widget_id INT,
			CONSTRAINT pk_named_pk PRIMARY KEY (tenant_id, widget_id)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "named_pk")
		if !columnByName(t, tb, "tenant_id").PrimaryKey {
			t.Error("tenant_id should be primary key via CONSTRAINT ... PRIMARY KEY")
		}
		if !columnByName(t, tb, "widget_id").PrimaryKey {
			t.Error("widget_id should be primary key via CONSTRAINT ... PRIMARY KEY")
		}
	})

	t.Run("a string literal containing -- is not treated as a comment", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE notes (
			id INT PRIMARY KEY,
			separator TEXT DEFAULT '-- not a comment'
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		tb := tableByName(t, tables, "notes")
		sep := columnByName(t, tb, "separator")
		if sep.Default != "'-- not a comment'" {
			t.Errorf("separator default = %q, want %q", sep.Default, "'-- not a comment'")
		}
	})

	t.Run("table-level FOREIGN KEY records a relationship", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE orders (
			id INT PRIMARY KEY,
			customer_id INT
		);
		CREATE TABLE line_items (
			id INT PRIMARY KEY,
			order_id INT,
			FOREIGN KEY (order_id) REFERENCES orders(id)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		items := tableByName(t, tables, "line_items")
		found := false
		for _, r := range items.Relationships {
			if r.ToTable == "orders" && r.Type == "many_to_one" {
				found = true
			}
		}
		if !found {
			t.Errorf("line_items relationships = %+v, want edge to orders", items.Relationships)
		}
	})

	t.Run("table-level FOREIGN KEY with CONSTRAINT name", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE parent (id INT PRIMARY KEY);
		CREATE TABLE child (
			parent_id INT,
			CONSTRAINT fk_child_parent FOREIGN KEY (parent_id) REFERENCES parent(id)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		child := tableByName(t, tables, "child")
		found := false
		for _, r := range child.Relationships {
			if r.ToTable == "parent" {
				found = true
			}
		}
		if !found {
			t.Errorf("child relationships = %+v, want edge to parent", child.Relationships)
		}
	})

	t.Run("ALTER TABLE ADD FOREIGN KEY records a relationship", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE a (id INT PRIMARY KEY);
		CREATE TABLE d (id INT PRIMARY KEY);
		ALTER TABLE d ADD CONSTRAINT fk_d_a FOREIGN KEY (id) REFERENCES a(id);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		d := tableByName(t, tables, "d")
		found := false
		for _, r := range d.Relationships {
			if r.ToTable == "a" {
				found = true
			}
		}
		if !found {
			t.Errorf("d relationships = %+v, want edge to a from ALTER TABLE", d.Relationships)
		}
	})

	t.Run("ALTER TABLE without CONSTRAINT keyword", func(t *testing.T) {
		path := writeSQL(t, `CREATE TABLE b (id INT PRIMARY KEY);
		CREATE TABLE c (b_id INT);
		ALTER TABLE c ADD FOREIGN KEY (b_id) REFERENCES b(id);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		c := tableByName(t, tables, "c")
		found := false
		for _, r := range c.Relationships {
			if r.ToTable == "b" {
				found = true
			}
		}
		if !found {
			t.Errorf("c relationships = %+v, want edge to b from ALTER TABLE", c.Relationships)
		}
	})

	t.Run("REFERENCES a (id) with a space preserves the column", func(t *testing.T) {
		// When tokenizeSQL splits "a (id)" into ["a", "(id)"], the old code
		// only looked at toks[i] and returned foreign_key "a" instead of "a.id".
		path := writeSQL(t, `CREATE TABLE parent2 (id INT PRIMARY KEY);
		CREATE TABLE child2 (
			parent_id INT REFERENCES parent2 (id)
		);`)
		tables, err := extractSQLDDLTables(path)
		if err != nil {
			t.Fatal(err)
		}
		child := tableByName(t, tables, "child2")
		pcol := columnByName(t, child, "parent_id")
		if pcol.ForeignKey != "parent2.id" {
			t.Errorf("parent_id foreign_key = %q, want %q", pcol.ForeignKey, "parent2.id")
		}
	})
}
