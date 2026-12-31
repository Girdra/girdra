package mongo

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//nolint:gocognit // The test checks each Mongo write in each repository method against its journal mutation.
func TestProductivityItemWritesUseJournal(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	files := token.NewFileSet()

	var declarations []ast.Decl

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "productivity_repository_") ||
			!strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		path := filepath.Clean(entry.Name())

		file, parseErr := parser.ParseFile(files, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse productivity repository %s: %v", path, parseErr)
		}

		declarations = append(declarations, file.Decls...)
	}

	writeMethods := map[string]struct{}{
		"InsertOne": {}, "ReplaceOne": {}, "UpdateOne": {}, "UpdateMany": {},
		"DeleteOne": {}, "DeleteMany": {}, "BulkWrite": {},
		"FindOneAndUpdate": {}, "FindOneAndDelete": {}, "FindOneAndReplace": {},
	}
	allowedMethods := map[string]struct{}{
		"createItem": {}, "UpdateItem": {}, "BulkUpdateItems": {},
	}

	for _, declaration := range declarations {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil {
			continue
		}

		hasItemWrite := false
		hasJournalMutation := false

		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}

			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			if _, writes := writeMethods[method.Sel.Name]; writes && isReceiverField(method.X, "items") {
				hasItemWrite = true
			}

			if (method.Sel.Name == "Mutate" || method.Sel.Name == "MutateMany") &&
				isReceiverField(method.X, "syncJournal") {
				hasJournalMutation = true
			}

			return true
		})

		if !hasItemWrite {
			continue
		}

		if _, allowed := allowedMethods[function.Name.Name]; !allowed {
			t.Errorf("%s writes organization_items outside the journal-backed mutation methods", function.Name.Name)

			continue
		}

		if !hasJournalMutation {
			t.Errorf("%s writes organization_items without SyncJournal.Mutate", function.Name.Name)
		}
	}
}

func isReceiverField(expression ast.Expr, field string) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != field {
		return false
	}

	receiver, ok := selector.X.(*ast.Ident)

	return ok && receiver.Name == "r"
}
