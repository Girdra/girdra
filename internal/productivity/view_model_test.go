package productivity

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestValidateViewConfigurationRejectsUnsupportedPresentation(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewTable, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
		Filters: []ViewFilter{{Field: "title", Operator: "contains", Values: []string{"x"}}},
		Sorts:   []ViewSort{{Field: "title", Direction: "asc"}}, Density: configurationDensityComfortable,
	}

	config.ListIDs = append(config.ListIDs, "list-2")
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("multi-list view accepted although ListsView only renders one list")
	}

	config.ListIDs = []string{"list-1"}

	config.Filters[0].Operator = "gt"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("unsupported filter accepted")
	}

	config.Filters[0] = ViewFilter{Field: "title", Operator: "contains", Values: []string{"x"}}

	config.GroupBy = "title"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("unsupported grouping accepted")
	}

	config.GroupBy = ""

	config.Columns[0].Field = "custom-field"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("custom field accepted although ListsView does not render it")
	}
}

func TestValidateViewConfigurationBoundsAndCombinableFilters(t *testing.T) {
	config := ViewConfiguration{
		Kind:    ViewTable,
		ListIDs: []string{"list-1"},
		Columns: []ViewColumn{{Field: "title"}, {Field: "status"}},
		Filters: []ViewFilter{
			{Field: "status", Operator: "eq", Values: []string{"open"}},
			{Field: "title", Operator: "contains", Values: []string{"urgent"}},
		},
		Sorts:   []ViewSort{{Field: "dueAt", Direction: "asc"}},
		Density: "compact",
	}
	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("expected valid configurable view, got %v", err)
	}

	for _, direction := range []string{sortAscending, sortDescending} {
		config.Sorts = []ViewSort{{Field: itemPublicIDField, Direction: direction}}
		if err := ValidateViewConfiguration(config); err != nil {
			t.Fatalf("public ID sort %q rejected: %v", direction, err)
		}
	}

	config.Sorts = []ViewSort{{Field: itemDueAtField, Direction: sortAscending}}

	for _, logic := range []string{"", "and", "or"} {
		config.FilterLogic = logic
		if err := ValidateViewConfiguration(config); err != nil {
			t.Fatalf("filter logic %q rejected: %v", logic, err)
		}
	}

	config.FilterLogic = "xor"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("unsupported filter logic was accepted")
	}

	config.FilterLogic = ""

	config.Filters[1].Operator = "eq"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("expected an unlisted filter operator to be rejected")
	}

	config.Filters = nil

	config.ListIDs = make([]string, maxConfiguredLists+1)
	for i := range config.ListIDs {
		config.ListIDs[i] = "list"
	}

	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("expected oversized list set to be rejected")
	}
}

func TestValidateViewConfigurationFilterExpressionBounds(t *testing.T) {
	config := ViewConfiguration{
		Kind:    ViewTable,
		ListIDs: []string{"list-1"},
		Columns: []ViewColumn{{Field: "title"}},
		Density: "comfortable",
		FilterExpression: &ViewFilterExpression{
			Logic: FilterLogicOr,
			Groups: []ViewFilterGroup{
				{ID: "group-1", Logic: FilterLogicAnd, Order: 1},
			},
			Filters: []ViewFilterExpressionFilter{
				{Order: 0, Field: "status", Operator: filterIn, Values: []string{"En cours"}},
				{
					ParentID: "group-1",
					Order:    0,
					Field:    "completedAt",
					Operator: "older-than-days",
					Values:   []string{"3"},
				},
				{ParentID: "group-1", Order: 1, Field: "dueAt", Operator: filterEmpty},
			},
		},
	}
	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("expected a valid nested filter expression, got %v", err)
	}

	emptyGroupConfig := config

	emptyGroupConfig.FilterExpression = &ViewFilterExpression{
		Logic: FilterLogicAnd,
		Groups: []ViewFilterGroup{
			{ID: "empty", Logic: FilterLogicOr, Order: 0},
		},
	}
	if err := ValidateViewConfiguration(emptyGroupConfig); err != nil {
		t.Fatalf("empty groups should be valid no-op expressions, got %v", err)
	}

	legacyConflict := config

	legacyConflict.Filters = []ViewFilter{{Field: "status", Operator: filterIn, Values: []string{"En cours"}}}
	if err := ValidateViewConfiguration(legacyConflict); err == nil {
		t.Fatal("filter expression accepted alongside legacy flat filters")
	}

	tooDeep := &ViewFilterExpression{Logic: FilterLogicAnd}
	parentID := ""

	for index := range maxViewFilterDepth + 1 {
		id := fmt.Sprintf("group-%d", index)
		tooDeep.Groups = append(tooDeep.Groups, ViewFilterGroup{
			ID: id, ParentID: parentID, Logic: FilterLogicAnd, Order: 0,
		})
		parentID = id
	}

	deepConfig := config

	deepConfig.FilterExpression = tooDeep
	if err := ValidateViewConfiguration(deepConfig); err == nil {
		t.Fatal("filter expression deeper than the configured maximum was accepted")
	}

	tooManyNodes := &ViewFilterExpression{Logic: FilterLogicAnd}
	for index := range maxViewFilterNodes {
		tooManyNodes.Groups = append(tooManyNodes.Groups, ViewFilterGroup{
			ID: fmt.Sprintf("group-%d", index), Logic: FilterLogicAnd, Order: index,
		})
	}

	largeConfig := config

	largeConfig.FilterExpression = tooManyNodes
	if err := ValidateViewConfiguration(largeConfig); err == nil {
		t.Fatal("filter expression with too many nodes was accepted")
	}

	tooManyFilters := &ViewFilterExpression{Logic: FilterLogicAnd}
	for index := range maxViewFilters + 1 {
		tooManyFilters.Filters = append(tooManyFilters.Filters, ViewFilterExpressionFilter{
			Order: index, Field: "status", Operator: filterIn, Values: []string{"En cours"},
		})
	}

	filterLimitConfig := config

	filterLimitConfig.FilterExpression = tooManyFilters
	if err := ValidateViewConfiguration(filterLimitConfig); err == nil {
		t.Fatal("filter expression with too many conditions was accepted")
	}
}

func TestValidateViewConfigurationAcceptsHierarchyFiltersAndRejectsInvalidDepth(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewList, ListIDs: []string{"list"}, Density: configurationDensityComfortable,
		Filters: []ViewFilter{
			{Field: "hasParent", Operator: filterEq, Values: []string{"true"}},
			{Field: "parentType", Operator: filterEq, Values: []string{"project"}},
			{Field: "depth", Operator: filterEq, Values: []string{"2"}},
			{Field: "descendants", Operator: "of", Values: []string{"root-id"}},
		},
	}
	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("valid hierarchy filters rejected: %v", err)
	}

	config.Filters[2].Values[0] = "-1"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("negative hierarchy depth accepted")
	}
}

func TestValidateViewConfigurationAcceptsChildrenModeAndHideClosed(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewList, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
		Density: configurationDensityComfortable, HideClosed: true,
	}

	for _, mode := range []string{"", ChildrenSeparate, ChildrenGrouped, ChildrenTree, ChildrenRoots} {
		config.Children = mode
		if err := ValidateViewConfiguration(config); err != nil {
			t.Fatalf("children mode %q rejected: %v", mode, err)
		}
	}

	config.Children = "accordion"
	if err := ValidateViewConfiguration(config); err == nil {
		t.Fatal("unknown children mode accepted")
	}
}

func TestValidateViewConfigurationAcceptsShowEmptyColumns(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewBoard, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
		Density: configurationDensityComfortable, ShowEmptyColumns: true,
	}

	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("board showing empty columns rejected: %v", err)
	}

	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(raw), `"showEmptyColumns":true`) {
		t.Fatalf("showEmptyColumns missing from JSON: %s", raw)
	}

	config.ShowEmptyColumns = false
	if raw, err = json.Marshal(config); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(raw), "showEmptyColumns") {
		t.Fatalf("default showEmptyColumns should be omitted: %s", raw)
	}
}

func TestValidateViewConfigurationAcceptsCustomFieldFilters(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewList, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
		Density: configurationDensityComfortable,
	}

	valid := []ViewFilter{
		{Field: "field:priority", Operator: "in", Values: []string{"Haute", "Urgente"}},
		{Field: "field:priority", Operator: "eq", Values: []string{"Haute"}},
		{Field: "field:notes", Operator: "contains", Values: []string{"devis"}},
		{Field: "field:budget", Operator: "empty"},
		{Field: "field:budget", Operator: "not-empty"},
	}
	for _, filter := range valid {
		config.Filters = []ViewFilter{filter}
		if err := ValidateViewConfiguration(config); err != nil {
			t.Fatalf("custom field filter %+v rejected: %v", filter, err)
		}
	}

	invalid := []ViewFilter{
		{Field: "field:", Operator: "eq", Values: []string{"x"}},
		{Field: "field:priority", Operator: "gt", Values: []string{"1"}},
		{Field: "field:priority", Operator: "eq"},
		{Field: "field:priority", Operator: "empty", Values: []string{"x"}},
		{Field: "priority", Operator: "eq", Values: []string{"x"}},
	}
	for _, filter := range invalid {
		config.Filters = []ViewFilter{filter}
		if err := ValidateViewConfiguration(config); err == nil {
			t.Fatalf("custom field filter %+v accepted", filter)
		}
	}
}

func TestFormulaTypedValidationAndEvaluation(t *testing.T) {
	formula := Formula{
		Name:       "Budget restant",
		ResultType: FormulaAmount,
		Expression: []FormulaInstruction{
			{Op: FormulaField, Field: "budget"},
			{Op: FormulaField, Field: "spent"},
			{Op: FormulaSub},
		},
	}

	fields := map[string]FormulaType{"budget": FormulaAmount, "spent": FormulaAmount}
	if err := ValidateFormula(formula, fields); err != nil {
		t.Fatalf("expected valid amount formula, got %v", err)
	}

	got, err := EvaluateFormula(formula.Expression, map[string]float64{"budget": 10000, "spent": 2750})
	if err != nil || got != 7250 {
		t.Fatalf("EvaluateFormula() = %v, %v; want 7250, nil", got, err)
	}

	if err := ValidateFormula(formula, map[string]FormulaType{
		"budget": FormulaAmount,
		"spent":  FormulaNumber,
	}); err == nil {
		t.Fatal("expected incompatible field types to fail validation")
	}
}

func TestFormulaRejectsUnboundedOrUnsafeExpressions(t *testing.T) {
	if err := ValidateFormula(Formula{
		Name:       "Bad",
		ResultType: FormulaNumber,
		Expression: []FormulaInstruction{{Op: FormulaConst, Type: FormulaNumber, Constant: math.Inf(1)}},
	}, nil); err == nil {
		t.Fatal("expected non-finite constant to be rejected")
	}

	if _, err := EvaluateFormula([]FormulaInstruction{
		{Op: FormulaConst, Type: FormulaNumber, Constant: 1},
		{Op: FormulaConst, Type: FormulaNumber, Constant: 0},
		{Op: FormulaDiv},
	}, nil); err == nil {
		t.Fatal("expected division by zero to fail at evaluation")
	}

	if err := ValidateFormula(Formula{
		Name:       "Unknown",
		ResultType: FormulaNumber,
		Expression: []FormulaInstruction{{Op: "call", Field: "os.exec"}},
	}, nil); err == nil {
		t.Fatal("expected arbitrary operators to be rejected")
	}
}

func TestAmountFormulaUsesExactInt64AndRejectsOverflow(t *testing.T) {
	max := int64(math.MaxInt64)
	one := int64(1)

	expression := []FormulaInstruction{
		{Op: FormulaField, Field: "amount"},
		{Op: FormulaConst, Type: FormulaAmount, AmountConstant: &one},
		{Op: FormulaAdd},
	}
	if _, err := EvaluateAmountFormula(expression, map[string]int64{"amount": max}); err == nil {
		t.Fatal("expected int64 amount overflow error")
	}

	got, err := EvaluateAmountFormula(
		[]FormulaInstruction{{Op: FormulaField, Field: "amount"}},
		map[string]int64{"amount": max},
	)
	if err != nil || got != max {
		t.Fatalf("exact amount = %d, %v; want %d", got, err, max)
	}
}
