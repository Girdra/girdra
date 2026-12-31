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

type journalSourceRange struct {
	start token.Pos
	end   token.Pos
}

func TestOrganizationItemRepositoryWritesStayInsideJournalTransactions(t *testing.T) {
	fset, files := parseRepositorySources(t)

	canonicalFields := organizationItemCollectionFields(files)
	if len(canonicalFields) == 0 {
		t.Fatal("no organization_items repository fields found; architecture guard is not effective")
	}

	for _, file := range files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}

			assertMethodWritesJournaled(t, fset, function, canonicalFields)
		}
	}
}

func parseRepositorySources(t *testing.T) (*token.FileSet, map[string]*ast.File) {
	t.Helper()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	fset := token.NewFileSet()
	parsed := make(map[string]*ast.File)

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, name, nil, parser.AllErrors)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		parsed[name] = file
	}

	return fset, parsed
}

func assertMethodWritesJournaled(
	t *testing.T,
	fset *token.FileSet,
	function *ast.FuncDecl,
	canonicalFields map[string]map[string]bool,
) {
	t.Helper()

	typeName, receiverName := methodReceiver(function)
	if typeName == "" {
		return
	}

	journalRanges := journalCallbackRanges(function.Body)
	helperBody := journaledWriteHelper(function.Name.Name)
	ast.Inspect(function.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		assertJournalHelperCall(t, fset, call, journalRanges)

		if helperBody {
			return true
		}

		assertCanonicalWrite(t, fset, call, receiverName, typeName, canonicalFields, journalRanges)

		return true
	})
}

func assertJournalHelperCall(
	t *testing.T,
	fset *token.FileSet,
	call *ast.CallExpr,
	journalRanges []journalSourceRange,
) {
	t.Helper()

	if isJournaledWriteHelperCall(call) && !positionInJournalRange(call.Pos(), journalRanges) {
		t.Errorf(
			"%s: helper %s is called outside a journal transaction",
			fset.Position(call.Pos()),
			callName(call),
		)
	}
}

func assertCanonicalWrite(
	t *testing.T,
	fset *token.FileSet,
	call *ast.CallExpr,
	receiverName, typeName string,
	canonicalFields map[string]map[string]bool,
	journalRanges []journalSourceRange,
) {
	t.Helper()

	if isInsertOrganizationItemCall(call) && !positionInJournalRange(call.Pos(), journalRanges) {
		t.Errorf(
			"%s: insertOrganizationItem is called outside a journal transaction",
			fset.Position(call.Pos()),
		)

		return
	}

	field, write := organizationItemWriteField(call, receiverName, canonicalFields[typeName])
	if write && !positionInJournalRange(call.Pos(), journalRanges) {
		t.Errorf(
			"%s: %s.%s.%s is outside a journal transaction",
			fset.Position(call.Pos()), typeName, field, callName(call),
		)
	}
}

func organizationItemCollectionFields(files map[string]*ast.File) map[string]map[string]bool {
	fields := make(map[string]map[string]bool)

	for _, file := range files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Body == nil ||
				!strings.HasPrefix(function.Name.Name, "New") {
				continue
			}

			registerConstructorCollections(function.Body, fields)
		}
	}

	return fields
}

func registerConstructorCollections(
	body *ast.BlockStmt,
	fields map[string]map[string]bool,
) {
	ast.Inspect(body, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if ok {
			registerOrganizationItemFields(literal, fields)
		}

		return true
	})
}

func registerOrganizationItemFields(
	literal *ast.CompositeLit,
	fields map[string]map[string]bool,
) {
	typeName := expressionTypeName(literal.Type)
	if typeName == "" {
		return
	}

	for _, element := range literal.Elts {
		field, ok := element.(*ast.KeyValueExpr)
		if !ok || collectionName(field.Value) != "organization_items" {
			continue
		}

		fieldName, ok := field.Key.(*ast.Ident)
		if !ok {
			continue
		}

		if fields[typeName] == nil {
			fields[typeName] = make(map[string]bool)
		}

		fields[typeName][fieldName.Name] = true
	}
}

func collectionName(expression ast.Expr) string {
	call, ok := expression.(*ast.CallExpr)
	if !ok {
		return ""
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Collection" || len(call.Args) != 1 {
		return ""
	}

	name, ok := call.Args[0].(*ast.BasicLit)
	if !ok || name.Kind != token.STRING {
		return ""
	}

	value, err := strconv.Unquote(name.Value)
	if err != nil {
		return ""
	}

	return value
}

func expressionTypeName(expression ast.Expr) string {
	if pointer, ok := expression.(*ast.StarExpr); ok {
		expression = pointer.X
	}

	identifier, ok := expression.(*ast.Ident)
	if !ok {
		return ""
	}

	return identifier.Name
}

func methodReceiver(function *ast.FuncDecl) (string, string) {
	if function.Recv == nil || len(function.Recv.List) != 1 ||
		len(function.Recv.List[0].Names) != 1 {
		return "", ""
	}

	return expressionTypeName(function.Recv.List[0].Type), function.Recv.List[0].Names[0].Name
}

func journalCallbackRanges(body *ast.BlockStmt) []journalSourceRange {
	var ranges []journalSourceRange

	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || !isJournalMutationCall(call) {
			return true
		}

		for _, argument := range call.Args {
			if callback, ok := argument.(*ast.FuncLit); ok {
				ranges = append(ranges, journalSourceRange{
					start: callback.Body.Pos(),
					end:   callback.Body.End(),
				})
			}
		}

		return true
	})

	return ranges
}

func isJournalMutationCall(call *ast.CallExpr) bool {
	switch callName(call) {
	case "Mutate", "MutateMany", "MutateScoped", "MutateScopedIf",
		"mutateOrganizationItem", "mutateOrganizationItemInWorkspace":
		return true
	default:
		return false
	}
}

func isJournaledWriteHelperCall(call *ast.CallExpr) bool {
	switch callName(call) {
	case "persistCanonicalSecurityTransactions", "persistCanonicalCashEntry",
		"updateCanonicalPatrimony":
		return true
	default:
		return false
	}
}

func journaledWriteHelper(name string) bool {
	switch name {
	case "persistCanonicalSecurityTransactions", "persistCanonicalCashEntry",
		"updateCanonicalPatrimony":
		return true
	default:
		return false
	}
}

func isInsertOrganizationItemCall(call *ast.CallExpr) bool {
	return callName(call) == "insertOrganizationItem"
}

func organizationItemWriteField(
	call *ast.CallExpr,
	receiverName string,
	fields map[string]bool,
) (string, bool) {
	if receiverName == "" || len(fields) == 0 || !isMongoWriteCall(call) {
		return "", false
	}

	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}

	fieldSelector, ok := method.X.(*ast.SelectorExpr)
	if !ok || !fields[fieldSelector.Sel.Name] {
		return "", false
	}

	receiver, ok := fieldSelector.X.(*ast.Ident)
	if !ok || receiver.Name != receiverName {
		return "", false
	}

	return fieldSelector.Sel.Name, true
}

func isMongoWriteCall(call *ast.CallExpr) bool {
	switch callName(call) {
	case "InsertOne", "ReplaceOne", "UpdateOne", "UpdateMany",
		"DeleteOne", "BulkWrite", "FindOneAndUpdate":
		return true
	default:
		return false
	}
}

func callName(call *ast.CallExpr) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}

	return selector.Sel.Name
}

func positionInJournalRange(position token.Pos, ranges []journalSourceRange) bool {
	for _, sourceRange := range ranges {
		if position >= sourceRange.start && position <= sourceRange.end {
			return true
		}
	}

	return false
}
