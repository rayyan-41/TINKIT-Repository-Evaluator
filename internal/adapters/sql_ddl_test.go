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
