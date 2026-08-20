package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

func TestORMIntrospectAdapter_Properties(t *testing.T) {
	a := NewORMIntrospectAdapter()
	if a.Name() != "orm-introspect" {
		t.Errorf("expected orm-introspect, got %q", a.Name())
	}
	if a.Category() != "database" {
		t.Errorf("expected database, got %q", a.Category())
	}
}

// writeModel drops a Python model file into a temp dir and returns its path.
func writeModel(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "models.py")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing model: %v", err)
	}
	return path
}

// This is fixture-python-fastapi/auth/models.py verbatim. Every assertion below
// describes something the adapter previously got wrong on this exact file.
const fastapiFixtureModel = `from sqlalchemy import Column, Integer, String, Boolean
from sqlalchemy.ext.declarative import declarative_base

Base = declarative_base()

class User(Base):
    __tablename__ = 'users'
    id = Column(Integer, primary_key=True)
    username = Column(String(50), unique=True)
    email = Column(String(100))
    hashed_password = Column(String(255))
    is_active = Column(Boolean, default=True)
`

func TestExtractTablesFromFile_SQLAlchemy(t *testing.T) {
	tables, err := extractTablesFromFile(writeModel(t, fastapiFixtureModel))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}

	// __tablename__ is the table that exists in the database. Reporting the
	// lowercased class name instead named a table nobody could query.
	if tables[0].Name != "users" {
		t.Errorf("expected table name from __tablename__ ('users'), got %q", tables[0].Name)
	}
	if len(tables[0].Columns) != 5 {
		t.Fatalf("expected 5 columns, got %d", len(tables[0].Columns))
	}

	byName := map[string]int{}
	for i, c := range tables[0].Columns {
		byName[c.Name] = i
	}

	id := tables[0].Columns[byName["id"]]
	if id.Type != "Integer" || !id.PrimaryKey {
		t.Errorf("id: got type %q primary_key=%v", id.Type, id.PrimaryKey)
	}

	// Column(String(50), unique=True) used to yield the type "String(50" --
	// the old pattern stopped at the type's own closing paren.
	username := tables[0].Columns[byName["username"]]
	if username.Type != "String(50)" {
		t.Errorf("expected the full parameterized type String(50), got %q", username.Type)
	}
	if !username.Unique {
		t.Error("expected unique=True to be recorded")
	}

	active := tables[0].Columns[byName["is_active"]]
	if active.Type != "Boolean" {
		t.Errorf("is_active type = %q", active.Type)
	}
	if active.Default != "True" {
		t.Errorf("expected default=True to be recorded, got %q", active.Default)
	}
}

func TestExtractTablesFromFile_SQLAlchemyRelationships(t *testing.T) {
	tables, err := extractTablesFromFile(writeModel(t, `from sqlalchemy import Column, Integer, String, ForeignKey
from sqlalchemy.orm import DeclarativeBase

class Base(DeclarativeBase):
    pass

class Order(Base):
    __tablename__ = 'orders'
    id = Column(Integer, primary_key=True)
    user_id = Column(Integer, ForeignKey('users.id'), nullable=False)
    note = Column(String(200), nullable=True)
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}

	rels := tables[0].Relationships
	if len(rels) != 1 || rels[0].ToTable != "users" || rels[0].Type != "many_to_one" {
		t.Fatalf("expected one many_to_one relationship to users, got %+v", rels)
	}

	var userID, note schema0Column
	for _, c := range tables[0].Columns {
		switch c.Name {
		case "user_id":
			userID = schema0Column{c.ForeignKey, c.Nullable}
		case "note":
			note = schema0Column{c.ForeignKey, c.Nullable}
		}
	}
	if userID.fk != "users.id" {
		t.Errorf("expected the reference as written, got %q", userID.fk)
	}
	if userID.nullable == nil || *userID.nullable {
		t.Error("expected user_id nullable=False")
	}
	if note.nullable == nil || !*note.nullable {
		t.Error("expected note nullable=True")
	}
}

// schema0Column keeps the relationship assertions above readable.
type schema0Column struct {
	fk       string
	nullable *bool
}

func TestExtractTablesFromFile_SQLAlchemy2Style(t *testing.T) {
	// SQLAlchemy 2.0 declares columns with mapped_column and a Mapped[...]
	// annotation. The old pattern only matched Column(.
	tables, err := extractTablesFromFile(writeModel(t, `from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column
from sqlalchemy import String

class Base(DeclarativeBase):
    pass

class Account(Base):
    __tablename__ = 'accounts'
    id: Mapped[int] = mapped_column(primary_key=True)
    slug: Mapped[str] = mapped_column(String(30), unique=True)
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 || tables[0].Name != "accounts" {
		t.Fatalf("expected the accounts table, got %+v", tables)
	}
	if len(tables[0].Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(tables[0].Columns))
	}
	if !tables[0].Columns[0].PrimaryKey {
		t.Error("expected id to be the primary key")
	}
	// mapped_column(primary_key=True) states no SQL type; the annotation is
	// the only type information the source carries.
	if tables[0].Columns[0].Type != "int" {
		t.Errorf("expected the Mapped[int] annotation as the type, got %q", tables[0].Columns[0].Type)
	}
	if tables[0].Columns[1].Type != "String(30)" || !tables[0].Columns[1].Unique {
		t.Errorf("slug: got %+v", tables[0].Columns[1])
	}
}

func TestExtractTablesFromFile_Django(t *testing.T) {
	tables, err := extractTablesFromFile(writeModel(t, `from django.db import models

class Product(models.Model):
    name = models.CharField(max_length=100, unique=True)
    price = models.FloatField(null=True)
    owner = models.ForeignKey('Vendor', on_delete=models.CASCADE)

    class Meta:
        db_table = 'catalog_products'

class Vendor(models.Model):
    name = models.CharField(max_length=100)
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}

	// Meta.db_table overrides the derived name, exactly as Django does.
	if tables[0].Name != "catalog_products" {
		t.Errorf("expected db_table to win, got %q", tables[0].Name)
	}
	if tables[1].Name != "vendor" {
		t.Errorf("expected the class-name fallback for Vendor, got %q", tables[1].Name)
	}

	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(tables[0].Columns))
	}
	if tables[0].Columns[0].Type != "CharField" || !tables[0].Columns[0].Unique {
		t.Errorf("name: got %+v", tables[0].Columns[0])
	}
	if n := tables[0].Columns[1].Nullable; n == nil || !*n {
		t.Error("expected price null=True")
	}
	rels := tables[0].Relationships
	if len(rels) != 1 || rels[0].ToTable != "Vendor" || rels[0].Type != "many_to_one" {
		t.Errorf("expected a many_to_one to Vendor, got %+v", rels)
	}
}

func TestExtractTablesFromFile_ClassBodyEnds(t *testing.T) {
	// A module-level assignment after a model must not be swallowed into it.
	tables, err := extractTablesFromFile(writeModel(t, `from sqlalchemy import Column, Integer
from sqlalchemy.ext.declarative import declarative_base

Base = declarative_base()

class Item(Base):
    __tablename__ = 'items'
    id = Column(Integer, primary_key=True)

DEFAULT_LIMIT = Column(Integer)
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Columns) != 1 {
		t.Errorf("expected the module-level Column to be outside the class, got %d columns", len(tables[0].Columns))
	}
}

func TestExtractDBSchemas(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "auth"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "vendor", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	model := []byte(fastapiFixtureModel)
	if err := os.WriteFile(filepath.Join(dir, "auth", "models.py"), model, 0o644); err != nil {
		t.Fatal(err)
	}
	// A vendored copy must not be reported as part of the repo's own schema.
	if err := os.WriteFile(filepath.Join(dir, "vendor", "lib", "models.py"), model, 0o644); err != nil {
		t.Fatal(err)
	}

	schemas, err := extractDBSchemas(dir, pathfilter.NewExcluder(pathfilter.EffectiveExcludes([]string{"vendor/"})))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(schemas) != 1 {
		t.Fatalf("expected 1 schema, got %d: %+v", len(schemas), schemas)
	}
	// Forward slashes on every host, per section 2.1.
	if schemas[0].Source != "auth/models.py" {
		t.Errorf("expected auth/models.py, got %q", schemas[0].Source)
	}
	if strings.Contains(schemas[0].Source, `\`) {
		t.Errorf("host separators leaked into the output: %q", schemas[0].Source)
	}
}
