package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

// The database category reported succeeded_empty on every JVM repository: the
// check stage detected Hibernate and marked `db` applicable, then the adapter
// read the .java files with a parser built for Python indentation and matched
// nothing.
func TestExtractJPATables(t *testing.T) {
	src := `package com.example.demo.orders;

import javax.persistence.*;

@Entity
@Table(name = "orders")
public class Order {
    @Id
    @GeneratedValue
    private Long id;

    @Column(name = "total_cents", nullable = false)
    private Integer totalCents;

    @Column(name = "email", unique = true, nullable = false, length = 255)
    private String email;

    @Column(name = "status")
    private String status = "pending";

    private Boolean archived;

    @ManyToOne
    @JoinColumn(name = "user_id")
    private User user;

    public Long getId() {
        return id;
    }
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "Order.java")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractJPATables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}

	table := tables[0]
	// @Table's name is the table that exists in the database; the class name is
	// only a fallback.
	if table.Name != "orders" {
		t.Errorf("table name = %q, want %q", table.Name, "orders")
	}

	byName := map[string]int{}
	for i, c := range table.Columns {
		byName[c.Name] = i
	}

	for _, want := range []string{"id", "total_cents", "email", "status", "archived", "user_id"} {
		if _, ok := byName[want]; !ok {
			t.Errorf("missing column %q; got %v", want, byName)
		}
	}

	if id := table.Columns[byName["id"]]; !id.PrimaryKey || id.Type != "Long" {
		t.Errorf("id = %+v, want primary key of type Long", id)
	}

	email := table.Columns[byName["email"]]
	if !email.Unique {
		t.Error("email: unique = true was declared and dropped")
	}
	// "not declared" and "declared nullable" are different facts (§2.2), which
	// is why Nullable is a pointer.
	if email.Nullable == nil || *email.Nullable {
		t.Errorf("email nullable = %v, want an explicit false", email.Nullable)
	}
	if archived := table.Columns[byName["archived"]]; archived.Nullable != nil {
		t.Errorf("archived nullable = %v, want unset: the field declares nothing", archived.Nullable)
	}

	if status := table.Columns[byName["status"]]; status.Default == "" {
		t.Error("status: the field initializer is its default and was dropped")
	}

	// getId() is a method, not a persisted field.
	if _, ok := byName["getId"]; ok {
		t.Error("a method was reported as a column")
	}

	if len(table.Relationships) != 1 {
		t.Fatalf("expected 1 relationship, got %v", table.Relationships)
	}
	if r := table.Relationships[0]; r.Type != "many_to_one" || r.ToTable != "user" {
		t.Errorf("relationship = %+v, want many_to_one to user", r)
	}
	if fk := table.Columns[byName["user_id"]]; fk.ForeignKey == "" {
		t.Error("the @JoinColumn backing the association carries no foreign key")
	}
}

// A class with no @Entity is not a table, however many fields it declares.
func TestExtractJPATables_IgnoresPlainClasses(t *testing.T) {
	src := `package com.example.demo;

public class LoginRequest {
    private String email;
    private String password;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "LoginRequest.java")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractJPATables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 0 {
		t.Errorf("expected no tables, got %+v", tables)
	}
}
