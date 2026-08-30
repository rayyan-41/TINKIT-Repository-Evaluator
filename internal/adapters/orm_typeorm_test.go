package adapters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

// The database category reported succeeded_empty on every TypeORM repository:
// the check stage detected TypeORM and marked `db` applicable, but no extractor
// existed to parse TypeScript decorator-based models.
func TestExtractTypeORMTables(t *testing.T) {
	src := `import { Entity, PrimaryGeneratedColumn, Column, ManyToOne } from 'typeorm';
import { Org } from './org.entity';

@Entity('users')
export class User {
  @PrimaryGeneratedColumn()
  id: number;

  @Column({ length: 100, unique: true })
  email: string;

  @Column({ nullable: true })
  name: string;

  @ManyToOne(() => Org)
  org: Org;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "user.entity.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}

	// @Entity('name') provides the table name. Reporting the class name
	// instead would name a table that does not exist in the database.
	if tables[0].Name != "users" {
		t.Errorf("expected table name from @Entity ('users'), got %q", tables[0].Name)
	}

	if len(tables[0].Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(tables[0].Columns))
	}

	byName := map[string]int{}
	for i, c := range tables[0].Columns {
		byName[c.Name] = i
	}

	id := tables[0].Columns[byName["id"]]
	if id.Type != "number" || !id.PrimaryKey {
		t.Errorf("id: got type %q primary_key=%v", id.Type, id.PrimaryKey)
	}

	email := tables[0].Columns[byName["email"]]
	if email.Type != "string" || !email.Unique {
		t.Errorf("email: got type %q unique=%v", email.Type, email.Unique)
	}

	name := tables[0].Columns[byName["name"]]
	if name.Nullable == nil || !*name.Nullable {
		t.Error("name: expected nullable=true")
	}

	// org is a relationship field, not a column.
	if _, ok := byName["org"]; ok {
		t.Error("org: a relationship field was reported as a column")
	}

	if len(tables[0].Relationships) != 1 {
		t.Fatalf("expected 1 relationship, got %d", len(tables[0].Relationships))
	}
	if r := tables[0].Relationships[0]; r.ToTable != "org" || r.Type != "many_to_one" {
		t.Errorf("relationship = %+v, want many_to_one to org", r)
	}
}

// @Entity with no argument falls back to the class name, lowercased.
func TestExtractTypeORMTables_NoEntityName(t *testing.T) {
	src := `import { Entity, PrimaryColumn, Column } from 'typeorm';

@Entity()
export class Product {
  @PrimaryColumn()
  id: number;

  @Column()
  name: string;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "product.entity.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "product" {
		t.Errorf("expected lowercased class name 'product', got %q", tables[0].Name)
	}
	if len(tables[0].Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(tables[0].Columns))
	}
	if !tables[0].Columns[0].PrimaryKey {
		t.Error("id: expected primary key")
	}
}

// A file with no @Entity yields no tables.
func TestExtractTypeORMTables_NoEntity(t *testing.T) {
	src := `export class LoginRequest {
  email: string;
  password: string;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "login-request.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 0 {
		t.Errorf("expected no tables, got %+v", tables)
	}
}

// @Column with a custom name overrides the field name.
func TestExtractTypeORMTables_CustomColumnName(t *testing.T) {
	src := `import { Entity, PrimaryGeneratedColumn, Column } from 'typeorm';

@Entity()
export class Order {
  @PrimaryGeneratedColumn()
  id: number;

  @Column({ name: 'total_cents' })
  totalCents: number;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "order.entity.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Columns[1].Name != "total_cents" {
		t.Errorf("expected column name from @Column ('total_cents'), got %q", tables[0].Columns[1].Name)
	}
}

// Multiple relationship types: OneToMany, OneToOne, ManyToMany.
func TestExtractTypeORMTables_AllRelationTypes(t *testing.T) {
	src := `import { Entity, PrimaryGeneratedColumn, OneToMany, OneToOne, ManyToMany } from 'typeorm';
import { Post } from './post.entity';
import { Profile } from './profile.entity';
import { Tag } from './tag.entity';

@Entity()
export class User {
  @PrimaryGeneratedColumn()
  id: number;

  @OneToMany(() => Post)
  posts: Post[];

  @OneToOne(() => Profile)
  profile: Profile;

  @ManyToMany(() => Tag)
  tags: Tag[];
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "user.entity.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if len(tables[0].Relationships) != 3 {
		t.Fatalf("expected 3 relationships, got %d", len(tables[0].Relationships))
	}

	rels := map[string]string{}
	for _, r := range tables[0].Relationships {
		rels[r.ToTable] = r.Type
	}
	if rels["post"] != "one_to_many" {
		t.Errorf("post: expected one_to_many, got %q", rels["post"])
	}
	if rels["profile"] != "one_to_one" {
		t.Errorf("profile: expected one_to_one, got %q", rels["profile"])
	}
	if rels["tag"] != "many_to_many" {
		t.Errorf("tag: expected many_to_many, got %q", rels["tag"])
	}
}

// TypeORM's own documentation writes the decorator and the property it
// annotates on one line as often as on two. The first version of this
// extractor required the property to start its own line, so every entity
// written in the inline style produced zero columns, was dropped as empty,
// and the repository reported no tables -- the exact silent failure the
// extractor was added to remove.
func TestExtractTypeORMTables_InlineDecorators(t *testing.T) {
	src := `import { Entity, Column, PrimaryGeneratedColumn, ManyToOne, OneToMany } from 'typeorm';

@Entity('organizations')
export class Org {
  @PrimaryGeneratedColumn() id: number;
  @Column({ length: 100, unique: true }) name: string;
  @OneToMany(() => Member, m => m.org) members: Member[];
}

@Entity()
export class Member {
  @PrimaryColumn() id: number;
  @Column({ nullable: true }) email: string;
  @ManyToOne(() => Org) org: Org;
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "entity.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	tables, err := extractTypeORMTables(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d: %+v", len(tables), tables)
	}
	if tables[0].Name != "organizations" {
		t.Errorf("expected @Entity('organizations') to name the table, got %q", tables[0].Name)
	}
	if tables[1].Name != "member" {
		t.Errorf("expected bare @Entity to fall back to the class name, got %q", tables[1].Name)
	}

	// The relation decorator nests parentheses. A non-greedy match would
	// stop at the first ")" and read "Member" as the property name.
	cols := map[string]schema.Column{}
	for _, c := range tables[0].Columns {
		cols[c.Name] = c
	}
	if len(cols) != 2 {
		t.Fatalf("expected 2 columns on organizations, got %d: %+v", len(cols), tables[0].Columns)
	}
	if id, ok := cols["id"]; !ok || !id.PrimaryKey {
		t.Errorf("expected id to be a primary key, got %+v", cols["id"])
	}
	if name, ok := cols["name"]; !ok || !name.Unique {
		t.Errorf("expected name to be unique, got %+v", cols["name"])
	}
	if len(tables[0].Relationships) != 1 || tables[0].Relationships[0].ToTable != "member" {
		t.Errorf("expected one relationship to member, got %+v", tables[0].Relationships)
	}

	// Member relates back to Org, whose @Entity argument renames the table
	// to "organizations". The relationship must name the table, not the
	// class, or it points at a table that does not exist.
	if len(tables[1].Relationships) != 1 || tables[1].Relationships[0].ToTable != "organizations" {
		t.Errorf("expected one relationship to organizations, got %+v", tables[1].Relationships)
	}
}
