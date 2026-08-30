package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

// The database category reported succeeded_empty on every Rails repository:
// the check stage detected ActiveRecord and marked `db` applicable, but no
// extractor existed to parse schema.rb or model files.
func TestExtractActiveRecordTables_SchemaRB(t *testing.T) {
	src := `ActiveRecord::Schema[7.0].define(version: 2024_01_01_000000) do
  create_table "users", force: :cascade do |t|
    t.string "email", limit: 100, null: false
    t.string "name"
    t.boolean "active", default: true
    t.index ["email"], unique: true
  end

  create_table "posts", force: :cascade do |t|
    t.string "title", null: false
    t.text "body"
    t.bigint "user_id", null: false
  end
end
`
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.rb")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractActiveRecordTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}

	if tables[0].Name != "users" {
		t.Errorf("expected table name 'users', got %q", tables[0].Name)
	}
	if tables[1].Name != "posts" {
		t.Errorf("expected table name 'posts', got %q", tables[1].Name)
	}

	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 columns in users, got %d", len(tables[0].Columns))
	}

	byName := map[string]int{}
	for i, c := range tables[0].Columns {
		byName[c.Name] = i
	}

	email := tables[0].Columns[byName["email"]]
	if email.Type != "string" {
		t.Errorf("email type = %q, want string", email.Type)
	}
	if email.Nullable == nil || *email.Nullable {
		t.Error("email: expected null: false")
	}
	if !email.Unique {
		t.Error("email: expected unique index")
	}

	name := tables[0].Columns[byName["name"]]
	if name.Nullable != nil {
		t.Errorf("name: expected no nullable constraint, got %v", name.Nullable)
	}

	active := tables[0].Columns[byName["active"]]
	if active.Default != "true" {
		t.Errorf("active: expected default=true, got %q", active.Default)
	}
}

// A model file with associations yields relationships.
func TestExtractActiveRecordTables_ModelFile(t *testing.T) {
	src := `class User < ApplicationRecord
  has_many :posts
  has_one :profile
  belongs_to :org
end
`
	dir := t.TempDir()
	path := filepath.Join(dir, "user.rb")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractActiveRecordTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}

	if tables[0].Name != "user" {
		t.Errorf("expected table name 'user', got %q", tables[0].Name)
	}

	if len(tables[0].Relationships) != 3 {
		t.Fatalf("expected 3 relationships, got %d", len(tables[0].Relationships))
	}

	rels := map[string]string{}
	for _, r := range tables[0].Relationships {
		rels[r.ToTable] = r.Type
	}
	// Rails symbols are plural for collections: has_many :posts targets
	// "posts", not "post". The relationship target is the symbol as written.
	if rels["posts"] != "one_to_many" {
		t.Errorf("posts: expected one_to_many, got %q", rels["posts"])
	}
	if rels["profile"] != "one_to_one" {
		t.Errorf("profile: expected one_to_one, got %q", rels["profile"])
	}
	if rels["org"] != "many_to_one" {
		t.Errorf("org: expected many_to_one, got %q", rels["org"])
	}
}

// A file with no model class and no create_table yields no tables.
func TestExtractActiveRecordTables_Empty(t *testing.T) {
	src := `# This is a Ruby file with no models
module Utils
  def self.format_name(name)
    name.strip.downcase
  end
end
`
	dir := t.TempDir()
	path := filepath.Join(dir, "utils.rb")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractActiveRecordTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 0 {
		t.Errorf("expected no tables, got %+v", tables)
	}
}

// A model with has_and_belongs_to_many.
func TestExtractActiveRecordTables_HABTM(t *testing.T) {
	src := `class Article < ApplicationRecord
  has_and_belongs_to_many :tags
end
`
	dir := t.TempDir()
	path := filepath.Join(dir, "article.rb")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractActiveRecordTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Relationships) != 1 {
		t.Fatalf("expected 1 relationship, got %d", len(tables[0].Relationships))
	}
	if r := tables[0].Relationships[0]; r.ToTable != "tags" || r.Type != "many_to_many" {
		t.Errorf("relationship = %+v, want many_to_many to tags", r)
	}
}

// A model inheriting from ActiveRecord::Base (older Rails convention).
func TestExtractActiveRecordTables_ARBase(t *testing.T) {
	src := `class Legacy < ActiveRecord::Base
  has_many :items
end
`
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.rb")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractActiveRecordTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "legacy" {
		t.Errorf("expected table name 'legacy', got %q", tables[0].Name)
	}
}
