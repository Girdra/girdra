package mongo

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

//nolint:gocognit // This guard intentionally checks package imports and every struct tag in one traversal.
func TestBusinessModelsKeepMongoBSONOutOfDomainPackages(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	packages := []string{
		"internal/productivity",
		"internal/workflow",
		"internal/recurrence",
		"internal/live",
		"internal/oidcclient",
	}

	for _, packagePath := range packages {
		t.Run(packagePath, func(t *testing.T) {
			entries, err := filepath.Glob(filepath.Join(root, packagePath, "*.go"))
			if err != nil {
				t.Fatal(err)
			}

			if len(entries) == 0 {
				t.Fatalf("no Go source files found under %s", packagePath)
			}

			for _, path := range entries {
				fileSet := token.NewFileSet()

				file, err := parser.ParseFile(fileSet, path, nil, parser.ParseComments)
				if err != nil {
					t.Fatalf("parse %s: %v", path, err)
				}

				for _, importSpec := range file.Imports {
					importPath, err := strconv.Unquote(importSpec.Path.Value)
					if err != nil {
						t.Fatalf("decode import in %s: %v", path, err)
					}

					if strings.HasPrefix(importPath, "go.mongodb.org/mongo-driver") ||
						importPath == "go.mongodb.org/mongo-driver/v2/bson" {
						t.Errorf("%s imports MongoDB driver package %q", path, importPath)
					}
				}

				ast.Inspect(file, func(node ast.Node) bool {
					field, ok := node.(*ast.Field)
					if !ok || field.Tag == nil {
						return true
					}

					tag, err := strconv.Unquote(field.Tag.Value)
					if err != nil {
						t.Errorf("decode struct tags in %s: %v", path, err)

						return true
					}

					if strings.Contains(tag, "bson:") {
						t.Errorf("%s:%d has a BSON tag outside internal/platform/mongo",
							path, fileSet.Position(field.Pos()).Line)
					}

					return true
				})
			}
		})
	}
}
