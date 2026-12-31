package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

const accentedFrench = "àâäçéèêëîïôöùûüœÀÂÇÉÈÊËÎÏÔÖÙÛŒ"

const (
	localizedStatusLabels = "localized status labels"
	multilingualSearch    = "multilingual search corpus"
	accentedSearch        = "accented search and excerpt behavior"
)

// These files contain intentional French data, not diagnostic text. Each test has a nearby
// comment or a name describing the legacy or multilingual behavior it protects.
var frenchFixtureAllowlist = map[string]string{
	"internal/productivity/status_vocabulary_test.go":                    "localized and historical status labels",
	"internal/itemcompletion/status_vocabulary_test.go":                  localizedStatusLabels,
	"internal/platform/api/status_vocabulary_test.go":                    localizedStatusLabels,
	"internal/calendar/calendar_test.go":                                 localizedStatusLabels,
	"internal/platform/mongo/productivity_search_integration_test.go":    multilingualSearch,
	"internal/platform/mongo/search_language_integration_test.go":        "English and French text-index behavior",
	"internal/platform/mongo/list_defaults_integration_test.go":          "values stored by existing instances",
	"internal/platform/app/dependency_notifier_test.go":                  "persisted legacy queue payload",
	"internal/platform/mongo/relation_choice_search_integration_test.go": accentedSearch,
	"internal/platform/api/global_search_http_test.go":                   "accent-insensitive global search corpus",
	"internal/platform/mongo/productivity_read_indexes_test.go":          accentedSearch,
	"internal/platform/api/productivity_http_test.go":                    "accent-insensitive global-search fixture",
	"internal/listtransfer/bundle_test.go":                               "French status labels in House exports",
}

// Fixture string literals are data, not comments or test diagnostics. The checker
// examines every test comment and every literal passed to a testing assertion or
// t.Run, so fixture data cannot hide a new French failure message.
type checker struct {
	files  *token.FileSet
	failed bool
}

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func check() error {
	c := checker{files: token.NewFileSet()}

	return filepath.Walk("internal", func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}

		return c.checkFile(path)
	})
}

func (c *checker) checkFile(path string) error {
	file, err := parser.ParseFile(c.files, path, nil, parser.ParseComments)
	if err != nil {
		return err
	}

	for _, group := range file.Comments {
		c.report(path, group.Pos(), "comment", group.Text())
	}

	if _, fixtureFile := frenchFixtureAllowlist[path]; !fixtureFile {
		c.checkFixtureStrings(path, file)
	}

	c.checkMessages(path, file)

	return nil
}

func (c *checker) checkFixtureStrings(path string, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if ok && literal.Kind == token.STRING {
			c.report(path, literal.Pos(), "fixture or code string", literal.Value)
		}

		return true
	})
}

func (c *checker) checkMessages(path string, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}

		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !isTestMessageCall(selector.Sel.Name) {
			return true
		}

		literal, ok := call.Args[0].(*ast.BasicLit)
		if ok && literal.Kind == token.STRING {
			c.report(path, literal.Pos(), "message", literal.Value)
		}

		return true
	})
}

func isTestMessageCall(name string) bool {
	switch name {
	case "Fatal", "Fatalf", "Error", "Errorf", "Run":
		return true
	default:
		return false
	}
}

func (c *checker) report(path string, position token.Pos, kind, text string) {
	if !strings.ContainsAny(text, accentedFrench) {
		return
	}

	fmt.Printf(
		"%s:%d: accented French in test %s: %s\n",
		path,
		c.files.Position(position).Line,
		kind,
		strings.TrimSpace(text),
	)
	c.failed = true
}
