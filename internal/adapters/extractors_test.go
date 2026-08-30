package adapters

import (
	"testing"
)

func TestExtractorsForExt_API(t *testing.T) {
	cases := []struct {
		ext  string
		want []string
	}{
		{".py", []string{"django", "fastapi", "flask"}},
		{".js", []string{"express"}},
		{".ts", []string{"express", "nest"}},
		{".java", []string{"spring"}},
		{".rb", []string{"rails"}},
		{".go", nil},
	}
	for _, c := range cases {
		t.Run(c.ext, func(t *testing.T) {
			got := ExtractorsForExt(c.ext, "api")
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("[%d] = %q, want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestExtractorsForExt_DB(t *testing.T) {
	cases := []struct {
		ext  string
		want []string
	}{
		// SQLAlchemy and Django ORM are two rules behind one parser, so
		// .py names a single kind. Returning one kind per rule made the
		// dispatch pick between two entries that resolve to the same
		// parser, which is a choice with no right answer.
		{".py", []string{"python_orm"}},
		{".prisma", []string{"prisma"}},
		{".ts", []string{"typeorm"}},
		{".java", []string{"hibernate"}},
		{".rb", []string{"activerecord"}},
		{".sql", []string{"sql_ddl"}},
		{".go", nil},
	}
	for _, c := range cases {
		t.Run(c.ext, func(t *testing.T) {
			got := ExtractorsForExt(c.ext, "db")
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("[%d] = %q, want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestCategoryExtensions(t *testing.T) {
	apiExts := CategoryExtensions("api")
	wantAPI := []string{".java", ".js", ".py", ".rb", ".ts"}
	if len(apiExts) != len(wantAPI) {
		t.Fatalf("api extensions: got %v, want %v", apiExts, wantAPI)
	}
	for i := range apiExts {
		if apiExts[i] != wantAPI[i] {
			t.Errorf("api ext[%d] = %q, want %q", i, apiExts[i], wantAPI[i])
		}
	}

	dbExts := CategoryExtensions("db")
	wantDB := []string{".java", ".prisma", ".py", ".rb", ".sql", ".ts"}
	if len(dbExts) != len(wantDB) {
		t.Fatalf("db extensions: got %v, want %v", dbExts, wantDB)
	}
	for i := range dbExts {
		if dbExts[i] != wantDB[i] {
			t.Errorf("db ext[%d] = %q, want %q", i, dbExts[i], wantDB[i])
		}
	}
}

func TestIsORMRule(t *testing.T) {
	orms := []string{"SQLAlchemy", "Django ORM", "Prisma", "TypeORM", "Hibernate", "ActiveRecord"}
	for _, name := range orms {
		if !IsORMRule(name) {
			t.Errorf("IsORMRule(%q) = false, want true", name)
		}
	}
	// Raw SQL DDL is db-category but not an ORM -- check.go reports a
	// different, accurate reason for it.
	if IsORMRule("Raw SQL DDL") {
		t.Error("IsORMRule(\"Raw SQL DDL\") = true, want false")
	}
	if IsORMRule("FastAPI") {
		t.Error("IsORMRule(\"FastAPI\") = true, want false")
	}
	if IsORMRule("nonexistent") {
		t.Error("IsORMRule(\"nonexistent\") = true, want false")
	}
}

func TestIsWebFrameworkRule(t *testing.T) {
	frameworks := []string{"FastAPI", "Django", "Flask", "Express", "NestJS", "Spring Boot", "Ruby on Rails"}
	for _, name := range frameworks {
		if !IsWebFrameworkRule(name) {
			t.Errorf("IsWebFrameworkRule(%q) = false, want true", name)
		}
	}
	if IsWebFrameworkRule("SQLAlchemy") {
		t.Error("IsWebFrameworkRule(\"SQLAlchemy\") = true, want false")
	}
	if IsWebFrameworkRule("nonexistent") {
		t.Error("IsWebFrameworkRule(\"nonexistent\") = true, want false")
	}
}

func TestRuleExists(t *testing.T) {
	for _, e := range ExtractorRegistry {
		if !RuleExists(e.Rule) {
			t.Errorf("RuleExists(%q) = false for registry entry", e.Rule)
		}
	}
	if RuleExists("nonexistent") {
		t.Error("RuleExists(\"nonexistent\") = true, want false")
	}
}

// Every db entry must carry the parser it dispatches to. A nil ParseTables
// would mean the extension gate admits a file that nothing then reads -- the
// silent skip the registry exists to make impossible.
func TestDBEntriesCarryAParser(t *testing.T) {
	for _, e := range ExtractorRegistry {
		if e.Category != "db" {
			continue
		}
		t.Run(e.Rule, func(t *testing.T) {
			if e.ParseTables == nil {
				t.Errorf("db rule %q has no ParseTables; its files would be admitted by the extension gate and then read by nothing", e.Rule)
			}
			if len(DBParsersForExt(e.Extensions[0])) == 0 {
				t.Errorf("db rule %q claims %q but DBParsersForExt returns no parser for it", e.Rule, e.Extensions[0])
			}
		})
	}
}

// Two rules sharing one extension must not produce two parsers for it unless
// they genuinely have two parsers, or every .py file would be read twice and
// its tables emitted twice.
func TestDBParsersForExtDeduplicates(t *testing.T) {
	cases := []struct {
		ext  string
		want int
	}{
		{".py", 1},
		{".prisma", 1},
		{".ts", 1},
		{".rb", 1},
		{".java", 1},
		{".sql", 1},
		{".go", 0},
	}
	for _, tc := range cases {
		t.Run(tc.ext, func(t *testing.T) {
			if got := len(DBParsersForExt(tc.ext)); got != tc.want {
				t.Errorf("DBParsersForExt(%q) returned %d parsers, want %d", tc.ext, got, tc.want)
			}
		})
	}
}
