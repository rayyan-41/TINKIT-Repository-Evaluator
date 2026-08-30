package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

// The database category reported succeeded_empty on every Prisma repository:
// the check stage detected Prisma and marked `db` applicable, but no extractor
// existed to parse schema.prisma files.
func TestExtractPrismaTables(t *testing.T) {
	src := `model User {
  id    Int     @id @default(autoincrement())
  email String  @unique @db.VarChar(100)
  name  String?
  posts Post[]
  @@map("users")
}

model Post {
  id        Int    @id @default(autoincrement())
  title     String
  author    User   @relation(fields: [authorId], references: [id])
  authorId  Int
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.prisma")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractPrismaTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}

	// @@map("users") overrides the model name. Reporting "user" instead
	// would name a table that does not exist in the database.
	if tables[0].Name != "users" {
		t.Errorf("expected table name from @@map ('users'), got %q", tables[0].Name)
	}
	if tables[1].Name != "post" {
		t.Errorf("expected table name from model name ('post'), got %q", tables[1].Name)
	}

	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 columns in users, got %d", len(tables[0].Columns))
	}

	byName := map[string]int{}
	for i, c := range tables[0].Columns {
		byName[c.Name] = i
	}

	id := tables[0].Columns[byName["id"]]
	if id.Type != "Int" || !id.PrimaryKey {
		t.Errorf("id: got type %q primary_key=%v", id.Type, id.PrimaryKey)
	}
	if id.Default != "autoincrement()" {
		t.Errorf("id: expected default=autoincrement(), got %q", id.Default)
	}

	email := tables[0].Columns[byName["email"]]
	if email.Type != "String" || !email.Unique {
		t.Errorf("email: got type %q unique=%v", email.Type, email.Unique)
	}

	name := tables[0].Columns[byName["name"]]
	if name.Nullable == nil || !*name.Nullable {
		t.Error("name: expected nullable=true for optional field")
	}

	// posts is a relationship field (list of another model), not a column.
	if _, ok := byName["posts"]; ok {
		t.Error("posts: a relationship field was reported as a column")
	}

	// User has a one_to_many relationship to Post via the posts field.
	if len(tables[0].Relationships) != 1 {
		t.Fatalf("expected 1 relationship on users, got %d", len(tables[0].Relationships))
	}
	if r := tables[0].Relationships[0]; r.ToTable != "post" || r.Type != "one_to_many" {
		t.Errorf("users relationship = %+v, want one_to_many to post", r)
	}

	// Post has a many_to_one relationship to User via the author field.
	// The target is the table User maps to ("users" via @@map), not the
	// model name. Naming the model meant a relationship pointed at a table
	// that does not exist, so a consumer joining relationships to tables
	// found nothing and had to go read schema.prisma itself.
	if len(tables[1].Relationships) != 1 {
		t.Fatalf("expected 1 relationship on post, got %d", len(tables[1].Relationships))
	}
	if r := tables[1].Relationships[0]; r.ToTable != "users" || r.Type != "many_to_one" {
		t.Errorf("post relationship = %+v, want many_to_one to users", r)
	}
}

// A model with no @@map uses the lowercased model name as the table name.
func TestExtractPrismaTables_NoMap(t *testing.T) {
	src := `model Product {
  id    Int    @id
  name  String @unique
  price Float
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.prisma")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractPrismaTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "product" {
		t.Errorf("expected lowercased model name 'product', got %q", tables[0].Name)
	}
	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(tables[0].Columns))
	}
	if !tables[0].Columns[0].PrimaryKey {
		t.Error("id: expected primary key")
	}
	if !tables[0].Columns[1].Unique {
		t.Error("name: expected unique")
	}
}

// A file with no model declarations yields no tables.
func TestExtractPrismaTables_Empty(t *testing.T) {
	src := `// This is a Prisma schema with no models
generator client {
  provider = "prisma-client-js"
}

datasource db {
  provider = "postgresql"
  url      = env("DATABASE_URL")
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.prisma")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractPrismaTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 0 {
		t.Errorf("expected no tables, got %+v", tables)
	}
}

// A model with constraints (@@unique, @@index) but no @@map.
func TestExtractPrismaTables_Constraints(t *testing.T) {
	src := `model Account {
  id     Int    @id @default(autoincrement())
  email  String @unique
  orgId  Int
  @@unique([email, orgId])
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.prisma")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractPrismaTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(tables[0].Columns))
	}
	if !tables[0].Columns[1].Unique {
		t.Error("email: expected unique")
	}
}
