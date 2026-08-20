package adapters

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type ORMIntrospectAdapter struct{}

func NewORMIntrospectAdapter() *ORMIntrospectAdapter {
	return &ORMIntrospectAdapter{}
}

func (a *ORMIntrospectAdapter) Name() string {
	return "orm-introspect"
}

func (a *ORMIntrospectAdapter) Category() string {
	return "database"
}

func (a *ORMIntrospectAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["db"]
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *ORMIntrospectAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	schemas, err := extractDBSchemas(repoPath)
	if err != nil {
		return &CategoryResult{
			Category: "database",
			Status:   schema.StatusFailed,
			Reason:   err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(schemas) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "database",
		Status:   status,
		Schemas:  schemas,
	}, nil
}

func extractDBSchemas(repoPath string) ([]schema.TableSchema, error) {
	var schemas []schema.TableSchema

	err := filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if shouldSkipDir(filepath.Dir(path)) {
			return filepath.SkipDir
		}

		ext := filepath.Ext(path)
		if ext != ".py" && ext != ".js" && ext != ".ts" && ext != ".java" && ext != ".rb" {
			return nil
		}

		tables, err := extractTablesFromFile(path)
		if err != nil {
			return nil
		}

		if len(tables) > 0 {
			relPath, _ := filepath.Rel(repoPath, path)
			schemas = append(schemas, schema.TableSchema{
				Source: relPath,
				Tables: tables,
			})
		}

		return nil
	})

	return schemas, err
}

var (
	sqlAlchemyModelRe = regexp.MustCompile(`class\s+(\w+)\(.*Base.*\):`)
	sqlAlchemyColRe   = regexp.MustCompile(`(\w+)\s*=\s*Column\(([^)]+)\)`)
	djangoModelRe     = regexp.MustCompile(`class\s+(\w+)\(.*models\.Model\):`)
	djangoFieldRe     = regexp.MustCompile(`(\w+)\s*=\s*models\.(\w+)Field\(`)
)

func extractTablesFromFile(path string) ([]schema.Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var tables []schema.Table
	var currentTable *schema.Table

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()

		if m := sqlAlchemyModelRe.FindStringSubmatch(line); m != nil {
			if currentTable != nil {
				tables = append(tables, *currentTable)
			}
			currentTable = &schema.Table{
				Name: strings.ToLower(m[1]),
			}
			continue
		}

		if m := djangoModelRe.FindStringSubmatch(line); m != nil {
			if currentTable != nil {
				tables = append(tables, *currentTable)
			}
			currentTable = &schema.Table{
				Name: strings.ToLower(m[1]),
			}
			continue
		}

		if currentTable != nil {
			if m := sqlAlchemyColRe.FindStringSubmatch(line); m != nil {
				col := schema.Column{
					Name: m[1],
					Type: extractColumnType(m[2]),
				}
				if strings.Contains(m[2], "primary_key") {
					col.PrimaryKey = true
				}
				currentTable.Columns = append(currentTable.Columns, col)
			}

			if m := djangoFieldRe.FindStringSubmatch(line); m != nil {
				col := schema.Column{
					Name: m[1],
					Type: djangoFieldType(m[2]),
				}
				if m[2] == "Auto" || strings.Contains(line, "primary_key=True") {
					col.PrimaryKey = true
				}
				currentTable.Columns = append(currentTable.Columns, col)
			}
		}
	}

	if currentTable != nil {
		tables = append(tables, *currentTable)
	}

	return tables, nil
}

func extractColumnType(typeStr string) string {
	typeStr = strings.TrimSpace(typeStr)
	parts := strings.Split(typeStr, ",")
	if len(parts) > 0 {
		t := strings.TrimSpace(parts[0])
		t = strings.Trim(t, "'\"")
		return t
	}
	return "unknown"
}

func djangoFieldType(fieldType string) string {
	typeMap := map[string]string{
		"Auto":       "AutoField",
		"Integer":    "IntegerField",
		"Char":       "CharField",
		"Text":       "TextField",
		"Boolean":    "BooleanField",
		"Date":       "DateField",
		"DateTime":   "DateTimeField",
		"Float":      "FloatField",
		"Decimal":    "DecimalField",
		"ForeignKey": "ForeignKey",
	}
	if t, ok := typeMap[fieldType]; ok {
		return t
	}
	return fieldType
}

func shouldSkipDir(path string) bool {
	base := filepath.Base(path)
	skipDirs := []string{".git", "node_modules", "vendor", ".tinkit", "__pycache__", ".venv", "venv"}
	for _, d := range skipDirs {
		if base == d {
			return true
		}
	}
	return false
}
