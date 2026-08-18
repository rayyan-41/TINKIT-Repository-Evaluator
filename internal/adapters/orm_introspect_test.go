package adapters

import (
	"os"
	"path/filepath"
	"testing"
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

func TestExtractTablesFromFile_SQLAlchemy(t *testing.T) {
	dir := t.TempDir()
	modelFile := filepath.Join(dir, "models.py")
	os.WriteFile(modelFile, []byte(`from sqlalchemy import Column, Integer, String
from sqlalchemy.ext.declarative import declarative_base

Base = declarative_base()

class User(Base):
    __tablename__ = 'users'
    id = Column(Integer, primary_key=True)
    name = Column(String(50))
    email = Column(String(100))
`), 0644)

	tables, err := extractTablesFromFile(modelFile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "user" {
		t.Errorf("expected table name 'user', got %q", tables[0].Name)
	}
	if len(tables[0].Columns) != 3 {
		t.Errorf("expected 3 columns, got %d", len(tables[0].Columns))
	}
}

func TestExtractTablesFromFile_Django(t *testing.T) {
	dir := t.TempDir()
	modelFile := filepath.Join(dir, "models.py")
	os.WriteFile(modelFile, []byte(`from django.db import models

class Product(models.Model):
    name = models.CharField(max_length=100)
    price = models.FloatField()
`), 0644)

	tables, err := extractTablesFromFile(modelFile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "product" {
		t.Errorf("expected table name 'product', got %q", tables[0].Name)
	}
}

func TestExtractDBSchemas(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "models.py"), []byte(`from sqlalchemy.ext.declarative import declarative_base
from sqlalchemy import Column, Integer
Base = declarative_base()
class Item(Base):
    __tablename__ = 'items'
    id = Column(Integer, primary_key=True)
`), 0644)

	schemas, err := extractDBSchemas(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(schemas) != 1 {
		t.Fatalf("expected 1 schema, got %d", len(schemas))
	}
	if len(schemas[0].Tables) != 1 {
		t.Errorf("expected 1 table in schema, got %d", len(schemas[0].Tables))
	}
}
