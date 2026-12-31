package productivity

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/domain"
)

// ViewKind describes the presentation of organization items. The UI chooses
// among these views based on the list's item types; it does not change data.
type ViewKind string

const (
	itemStatusField            = "status"
	itemTitleField             = "title"
	itemPublicIDField          = "publicId"
	FilterLogicAnd             = "and" // FilterLogicAnd requires every completed filter to match.
	FilterLogicOr              = "or"  // FilterLogicOr requires at least one completed filter to match.
	ViewList          ViewKind = "list"
	ViewTable         ViewKind = "table"
	ViewCards         ViewKind = "cards"
	ViewCalendar      ViewKind = "calendar"
	ViewBoard         ViewKind = "board"
)

type ViewColumn struct {
	Field string `json:"field"`
	Label string `json:"label,omitempty"`
}

type ViewFilter struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// ViewFilterExpression is a flat, ordered representation of a boolean tree.
// ParentID is empty for children of the root group; nested groups use stable IDs.
type ViewFilterExpression struct {
	Logic   string                       `json:"logic"`
	Groups  []ViewFilterGroup            `json:"groups,omitempty"`
	Filters []ViewFilterExpressionFilter `json:"filters,omitempty"`
}

type ViewFilterGroup struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"`
	Logic    string `json:"logic"`
	Order    int    `json:"order"`
}

type ViewFilterExpressionFilter struct {
	ParentID string   `json:"parentId,omitempty"`
	Order    int      `json:"order"`
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

type ViewSort struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

// ViewConfiguration is the portable, JSON-safe configuration shared by the
// REST API, MCP tools, and web client.
type ViewConfiguration struct {
	Kind             ViewKind              `json:"kind"`
	ListIDs          []string              `json:"listIds"`
	Columns          []ViewColumn          `json:"columns"`
	Filters          []ViewFilter          `json:"filters"`
	FilterLogic      string                `json:"filterLogic,omitempty"`
	FilterExpression *ViewFilterExpression `json:"filterExpression,omitempty"`
	Sorts            []ViewSort            `json:"sorts"`
	GroupBy          string                `json:"groupBy,omitempty"`
	Density          string                `json:"density"`
	// Children chooses how child items appear: "separate" rows (the default when empty),
	// "grouped" under their parent, a collapsible "tree" or "roots" only.
	Children string `json:"children,omitempty"`
	// HideClosed is retained for compatibility with older saved views.
	HideClosed bool `json:"hideClosed,omitempty"`
	// VisibleStatuses limits Board columns. An empty value keeps every status visible.
	VisibleStatuses []string `json:"visibleStatuses,omitempty"`
	// ShowEmptyColumns keeps empty Board columns visible. False hides them (the default).
	ShowEmptyColumns bool `json:"showEmptyColumns,omitempty"`
}

// Child display modes of a view; the empty value means separate rows.
const (
	ChildrenSeparate = "separate"
	ChildrenGrouped  = "grouped"
	ChildrenTree     = "tree"
	ChildrenRoots    = "roots"
)

// ValidateViewConfiguration enforces bounded, allow-listed presentation
// configuration. Field existence and type checks are performed by the caller
// against the selected lists' field definitions.
//
//nolint:gocognit // Keep the transport contract checks together so callers cannot validate only a subset.
func ValidateViewConfiguration(config ViewConfiguration) error {
	switch config.Kind {
	case ViewList, ViewTable, ViewCards, ViewCalendar, ViewBoard:
	default:
		return fmt.Errorf("%w: type de vue invalide", errInvalidProductivityView)
	}

	if len(config.ListIDs) != 1 {
		return fmt.Errorf("%w: cette interface prend en charge une seule liste par vue", errInvalidProductivityView)
	}

	seenLists := make(map[string]struct{}, len(config.ListIDs))
	for _, id := range config.ListIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%w: identifiant de liste vide", errInvalidProductivityView)
		}

		if _, exists := seenLists[id]; exists {
			return fmt.Errorf("%w: liste dupliquée", errInvalidProductivityView)
		}

		seenLists[id] = struct{}{}
	}

	if len(config.Columns) > maxConfiguredColumns || len(config.Filters) > maxConfiguredFilters ||
		len(config.Sorts) > maxConfiguredSorts {
		return fmt.Errorf("%w: configuration trop volumineuse", errInvalidProductivityView)
	}

	if config.FilterExpression != nil && (len(config.Filters) != 0 || config.FilterLogic != "") {
		return fmt.Errorf("%w: expression de filtres incompatible avec les filtres plats", errInvalidProductivityView)
	}

	if len(config.VisibleStatuses) > maxListStatuses {
		return fmt.Errorf("%w: trop de colonnes Board visibles", errInvalidProductivityView)
	}

	if config.Density != configurationDensityComfortable &&
		config.Density != configurationDensityCompact {
		return fmt.Errorf("%w: densité invalide", errInvalidProductivityView)
	}

	return validateViewControls(config)
}

const (
	itemTypeField      = "type"
	itemDueAtField     = "dueAt"
	maxViewFilters     = 8
	maxViewSorts       = 3
	maxViewFilterNodes = 32
	maxViewFilterDepth = 3
	filterEq           = "eq"
	filterIn           = "in"
	filterContains     = "contains"
	filterBefore       = "before"
	filterAfter        = "after"
	filterOn           = "on"
	filterEmpty        = "empty"
	filterNotEmpty     = "not-empty"
	sortAscending      = "asc"
	sortDescending     = "desc"
	maxDateFilterLn    = 10
	// Filters on the hierarchy and on completion.
	filterCompletedAt   = "completedAt"
	filterHasParent     = "hasParent"
	filterIsParent      = "isParent"
	filterParentID      = "parentId"
	filterParentType    = "parentType"
	filterDepth         = "depth"
	filterDescendants   = "descendants"
	filterOlderThanDays = "older-than-days"
	filterNewerThanDays = "newer-than-days"
	filterTrue          = "true"
	filterFalse         = "false"
	// itemAssigneesField filters and shows the assigned members; the value
	// AssigneeMe stands for the person who reads the view.
	itemAssigneesField = "assignees"
	AssigneeMe         = "me"
)

func validateViewControls(config ViewConfiguration) error {
	if config.FilterLogic != "" && config.FilterLogic != FilterLogicAnd && config.FilterLogic != FilterLogicOr {
		return fmt.Errorf("%w: logique de filtres non prise en charge", errInvalidProductivityView)
	}

	if config.FilterExpression != nil {
		nodes, filters, err := validateViewFilterExpression(*config.FilterExpression)
		if err != nil {
			return err
		}

		if nodes > maxViewFilterNodes || filters > maxViewFilters {
			return fmt.Errorf("%w: expression de filtres trop volumineuse", errInvalidProductivityView)
		}
	}

	for _, column := range config.Columns {
		if !supportedViewColumn(column.Field) {
			return fmt.Errorf("%w: champ de colonne non pris en charge", errInvalidProductivityView)
		}
	}

	if len(config.Filters) > maxViewFilters || len(config.Sorts) > maxViewSorts {
		return fmt.Errorf("%w: nombre de filtres ou tris non pris en charge", errInvalidProductivityView)
	}

	for _, filter := range config.Filters {
		if !supportedViewFilter(filter) {
			return fmt.Errorf("%w: filtre non pris en charge", errInvalidProductivityView)
		}
	}

	seenSorts := make(map[string]struct{}, len(config.Sorts))
	for _, sort := range config.Sorts {
		if !supportedListViewSort(sort.Field) || (sort.Direction != sortAscending && sort.Direction != sortDescending) {
			return fmt.Errorf("%w: tri non pris en charge", errInvalidProductivityView)
		}

		if _, exists := seenSorts[sort.Field]; exists {
			return fmt.Errorf("%w: tri dupliqué", errInvalidProductivityView)
		}

		seenSorts[sort.Field] = struct{}{}
	}

	switch config.GroupBy {
	case "", itemStatusField, itemTypeField, itemDueAtField:
	default:
		if !isCustomFieldRef(config.GroupBy) {
			return fmt.Errorf("%w: regroupement non pris en charge", errInvalidProductivityView)
		}
	}

	switch config.Children {
	case "", ChildrenSeparate, ChildrenGrouped, ChildrenTree, ChildrenRoots:
	default:
		return fmt.Errorf("%w: affichage des sous-items non pris en charge", errInvalidProductivityView)
	}

	return nil
}

func validateViewFilterExpression(expression ViewFilterExpression) (int, int, error) {
	if expression.Logic != FilterLogicAnd && expression.Logic != FilterLogicOr {
		return 0, 0, fmt.Errorf("%w: logique racine de l’expression invalide", errInvalidProductivityView)
	}

	nodes, filters := 1+len(expression.Groups)+len(expression.Filters), len(expression.Filters)
	if nodes > maxViewFilterNodes || filters > maxViewFilters {
		return nodes, filters, fmt.Errorf("%w: expression de filtres trop volumineuse", errInvalidProductivityView)
	}

	groups, err := indexFilterExpressionGroups(expression)
	if err != nil {
		return nodes, filters, err
	}

	if err = validateFilterExpressionDepth(groups); err != nil {
		return nodes, filters, err
	}

	return nodes, filters, nil
}

func indexFilterExpressionGroups(expression ViewFilterExpression) (map[string]ViewFilterGroup, error) {
	groups := make(map[string]ViewFilterGroup, len(expression.Groups))

	orders := make(map[string]map[int]struct{})
	for _, group := range expression.Groups {
		if strings.TrimSpace(group.ID) == "" || len(group.ID) > maxCustomFieldRefLen ||
			(group.Logic != FilterLogicAnd && group.Logic != FilterLogicOr) ||
			!claimFilterExpressionOrder(orders, group.ParentID, group.Order) {
			return nil, fmt.Errorf("%w: groupe de filtres invalide", errInvalidProductivityView)
		}

		if _, exists := groups[group.ID]; exists {
			return nil, fmt.Errorf("%w: identifiant de groupe dupliqué", errInvalidProductivityView)
		}

		groups[group.ID] = group
	}

	for _, filter := range expression.Filters {
		viewFilter := ViewFilter{Field: filter.Field, Operator: filter.Operator, Values: filter.Values}
		if !supportedViewFilter(viewFilter) ||
			!claimFilterExpressionOrder(orders, filter.ParentID, filter.Order) {
			return nil, fmt.Errorf("%w: filtre non pris en charge dans l’expression", errInvalidProductivityView)
		}
	}

	for _, group := range expression.Groups {
		if group.ParentID != "" {
			if _, exists := groups[group.ParentID]; !exists {
				return nil, fmt.Errorf("%w: parent de groupe introuvable", errInvalidProductivityView)
			}
		}
	}

	for _, filter := range expression.Filters {
		if filter.ParentID != "" {
			if _, exists := groups[filter.ParentID]; !exists {
				return nil, fmt.Errorf("%w: parent de filtre introuvable", errInvalidProductivityView)
			}
		}
	}

	return groups, nil
}

func claimFilterExpressionOrder(orders map[string]map[int]struct{}, parentID string, order int) bool {
	if order < 0 {
		return false
	}

	if orders[parentID] == nil {
		orders[parentID] = make(map[int]struct{})
	}

	if _, exists := orders[parentID][order]; exists {
		return false
	}

	orders[parentID][order] = struct{}{}

	return true
}

func validateFilterExpressionDepth(groups map[string]ViewFilterGroup) error {
	visiting := make(map[string]bool, len(groups))
	depths := make(map[string]int, len(groups))

	var depthOf func(string) (int, error)

	depthOf = func(id string) (int, error) {
		if depth, exists := depths[id]; exists {
			return depth, nil
		}

		if visiting[id] {
			return 0, fmt.Errorf("%w: cycle dans les groupes de filtres", errInvalidProductivityView)
		}

		visiting[id] = true
		group := groups[id]
		depth := 1

		if group.ParentID != "" {
			parentDepth, err := depthOf(group.ParentID)
			if err != nil {
				return 0, err
			}

			depth = parentDepth + 1
		}

		visiting[id] = false

		if depth > maxViewFilterDepth {
			return 0, fmt.Errorf("%w: profondeur de groupe excessive", errInvalidProductivityView)
		}

		depths[id] = depth

		return depth, nil
	}
	for id := range groups {
		if _, err := depthOf(id); err != nil {
			return err
		}
	}

	return nil
}

// customFieldRefPrefix marks a column or sort that stands for a custom field of the
// list: `field:<id>`. The view stores only the reference; a field archived since is
// simply not shown, so no lookup is needed to validate it.
const (
	customFieldRefPrefix = "field:"
	maxCustomFieldRefLen = 80
)

func isCustomFieldRef(field string) bool {
	id, ok := strings.CutPrefix(field, customFieldRefPrefix)

	return ok && strings.TrimSpace(id) != "" && len(field) <= maxCustomFieldRefLen
}

func supportedViewColumn(field string) bool {
	switch field {
	case itemTitleField, itemStatusField, itemDueAtField, itemTypeField, itemAssigneesField:
		return true
	default:
		return isCustomFieldRef(field)
	}
}

// supportedViewFilter allow-lists field/operator pairs. Each operator is bound to
// the field type so a client cannot ask for a comparison the read side cannot run.
func supportedViewFilter(filter ViewFilter) bool {
	switch filter.Field {
	case itemTitleField:
		return filter.Operator == filterContains && validFilterValues(filter, 1)
	case itemStatusField, itemTypeField:
		return (filter.Operator == filterEq || filter.Operator == filterIn) &&
			validFilterValues(filter, maxFilterValues)
	case itemDueAtField:
		switch filter.Operator {
		case filterBefore, filterAfter, filterOn:
			return validFilterValues(filter, 1) && len(filter.Values[0]) == maxDateFilterLn
		case filterEmpty, filterNotEmpty:
			return len(filter.Values) == 0
		}
	case filterCompletedAt:
		return supportedCompletionDateFilter(filter)
	case filterHasParent, filterIsParent:
		return filter.Operator == filterEq && len(filter.Values) == 1 &&
			(filter.Values[0] == filterTrue || filter.Values[0] == filterFalse)
	case filterParentID, filterParentType, filterDepth:
		if (filter.Operator != filterEq && filter.Operator != filterIn) ||
			!validFilterValues(filter, maxFilterValues) {
			return false
		}

		if filter.Field != filterDepth {
			return true
		}

		for _, value := range filter.Values {
			depth, err := strconv.Atoi(value)
			if err != nil || depth < 0 || depth > maxItemHierarchyDepth {
				return false
			}
		}

		return true
	case filterDescendants:
		return filter.Operator == "of" && validFilterValues(filter, 1)
	case itemAssigneesField:
		if filter.Operator == filterEmpty || filter.Operator == filterNotEmpty {
			return len(filter.Values) == 0
		}

		return filter.Operator == filterIn && validFilterValues(filter, maxFilterValues)
	}

	return isCustomFieldRef(filter.Field) && supportedCustomFieldFilter(filter)
}

func supportedCompletionDateFilter(filter ViewFilter) bool {
	if !validFilterValues(filter, 1) {
		return false
	}

	switch filter.Operator {
	case filterBefore, filterAfter:
		_, err := time.Parse("2006-01-02", filter.Values[0])

		return err == nil
	case filterOlderThanDays, filterNewerThanDays:
		days, err := strconv.Atoi(filter.Values[0])

		return err == nil && days >= 0 && days <= 36500
	default:
		return false
	}
}

// supportedCustomFieldFilter bounds the comparisons offered on a custom field: the
// stored view only carries the field reference, the value type is checked on read.
func supportedCustomFieldFilter(filter ViewFilter) bool {
	switch filter.Operator {
	case filterEq, filterIn, filterContains:
		return validFilterValues(filter, maxFilterValues)
	case filterEmpty, filterNotEmpty:
		return len(filter.Values) == 0
	default:
		return false
	}
}

func validFilterValues(filter ViewFilter, limit int) bool {
	if len(filter.Values) == 0 || len(filter.Values) > limit {
		return false
	}

	for _, value := range filter.Values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}

	return true
}

func supportedListViewSort(field string) bool {
	switch field {
	case itemOrderField, itemTitleField, itemPublicIDField, itemDueAtField, itemStatusField, itemTypeField:
		return true
	default:
		return isCustomFieldRef(field)
	}
}

// Formula expressions use a bounded postfix instruction stream, not arbitrary
// source code or recursive ASTs.
type Formula struct {
	Name       string               `json:"name"`
	ResultType FormulaType          `json:"resultType"`
	Expression []FormulaInstruction `json:"expression"`
}

type FormulaType string

const (
	FormulaNumber      FormulaType = "number"
	FormulaAmount      FormulaType = "amount"
	FormulaBoolean     FormulaType = "boolean"
	FormulaText        FormulaType = "text"
	FormulaDate        FormulaType = "date"
	FormulaCheckbox    FormulaType = "checkbox"
	FormulaSelect      FormulaType = "select"
	FormulaMultiSelect FormulaType = "multi-select"
)

type FormulaOperator string

const (
	FormulaField FormulaOperator = "field"
	FormulaConst FormulaOperator = "const"
	FormulaAdd   FormulaOperator = "add"
	FormulaSub   FormulaOperator = "sub"
	FormulaMul   FormulaOperator = "mul"
	FormulaDiv   FormulaOperator = "div"
)

type FormulaInstruction struct {
	Op             FormulaOperator `json:"op"`
	Field          string          `json:"field,omitempty"`
	Type           FormulaType     `json:"type,omitempty"`
	Constant       float64         `json:"constant,omitempty"`
	AmountConstant *int64          `json:"amountConstant,omitempty"`
}

const (
	maxConfiguredLists   = 20
	maxConfiguredColumns = 40
	maxConfiguredFilters = 40
	maxConfiguredSorts   = 5
	maxFilterValues      = 50
	maxFormulaNodes      = 64
	maxFormulaStack      = 32
	maxExactInteger      = 9007199254740991
)

var errInvalidProductivityView = domain.ErrInvalid

// ValidateFormula checks expression size, type consistency, and the selected
// list's field type allow-list before the read model evaluates it.
func ValidateFormula(formula Formula, fields map[string]FormulaType) error {
	if strings.TrimSpace(formula.Name) == "" || !validFormulaType(formula.ResultType) {
		return fmt.Errorf("%w: formule sans nom ou type invalide", errInvalidProductivityView)
	}

	if len(formula.Expression) == 0 || len(formula.Expression) > maxFormulaNodes {
		return fmt.Errorf("%w: formule trop complexe", errInvalidProductivityView)
	}

	stack := make([]FormulaType, 0, maxFormulaStack)

	for _, instruction := range formula.Expression {
		if err := applyFormulaInstruction(instruction, fields, &stack); err != nil {
			return err
		}

		if len(stack) > maxFormulaStack {
			return fmt.Errorf("%w: pile de formule trop profonde", errInvalidProductivityView)
		}
	}

	if len(stack) != 1 || stack[0] != formula.ResultType {
		return fmt.Errorf("%w: type de résultat incohérent", errInvalidProductivityView)
	}

	return nil
}

func applyFormulaInstruction(
	instruction FormulaInstruction,
	fields map[string]FormulaType,
	stack *[]FormulaType,
) error {
	switch instruction.Op {
	case FormulaField:
		fieldType, exists := fields[instruction.Field]
		if !exists || !validFormulaType(fieldType) {
			return fmt.Errorf("%w: champ de formule inconnu", errInvalidProductivityView)
		}

		*stack = append(*stack, fieldType)
	case FormulaConst:
		if (instruction.Type != FormulaNumber && instruction.Type != FormulaAmount) ||
			math.IsNaN(instruction.Constant) || math.IsInf(instruction.Constant, 0) {
			return fmt.Errorf("%w: constante de formule invalide", errInvalidProductivityView)
		}

		if instruction.Type == FormulaAmount && instruction.AmountConstant == nil &&
			(math.Trunc(instruction.Constant) != instruction.Constant || math.Abs(instruction.Constant) > maxExactInteger) {
			return fmt.Errorf("%w: constante monétaire hors centimes entiers", errInvalidProductivityView)
		}

		if instruction.Type != FormulaAmount && instruction.AmountConstant != nil {
			return fmt.Errorf("%w: constante monétaire sur un champ non monétaire", errInvalidProductivityView)
		}

		*stack = append(*stack, instruction.Type)
	case FormulaAdd, FormulaSub, FormulaMul, FormulaDiv:
		if len(*stack) < 2 {
			return fmt.Errorf("%w: formule mal formée", errInvalidProductivityView)
		}

		values := *stack
		right, left := values[len(values)-1], values[len(values)-2]
		*stack = values[:len(values)-2]

		if left != right || (left != FormulaNumber && left != FormulaAmount) {
			return fmt.Errorf("%w: types incompatibles dans la formule", errInvalidProductivityView)
		}

		if left == FormulaAmount && (instruction.Op == FormulaMul || instruction.Op == FormulaDiv) {
			return fmt.Errorf("%w: les montants ne se multiplient ni ne se divisent", errInvalidProductivityView)
		}

		*stack = append(*stack, left)
	default:
		return fmt.Errorf("%w: opérateur de formule interdit", errInvalidProductivityView)
	}

	return nil
}

func validFormulaType(value FormulaType) bool {
	return value == FormulaNumber || value == FormulaAmount || value == FormulaBoolean
}

// EvaluateFormula evaluates the already validated arithmetic AST in the
// server-side read model. Amounts remain integer minor units.
func EvaluateFormula(expression []FormulaInstruction, values map[string]float64) (float64, error) {
	if len(expression) == 0 || len(expression) > maxFormulaNodes {
		return 0, fmt.Errorf("%w: formule trop complexe", errInvalidProductivityView)
	}

	stack := make([]float64, 0, maxFormulaStack)

	for _, instruction := range expression {
		switch instruction.Op {
		case FormulaField:
			value, exists := values[instruction.Field]
			if !exists {
				return 0, fmt.Errorf("%w: valeur de champ absente", errInvalidProductivityView)
			}

			stack = append(stack, value)
		case FormulaConst:
			stack = append(stack, instruction.Constant)
		case FormulaAdd, FormulaSub, FormulaMul, FormulaDiv:
			if len(stack) < 2 {
				return 0, fmt.Errorf("%w: formule mal formée", errInvalidProductivityView)
			}

			right, left := stack[len(stack)-1], stack[len(stack)-2]
			stack = stack[:len(stack)-2]

			var value float64

			switch instruction.Op {
			case FormulaAdd:
				value = left + right
			case FormulaSub:
				value = left - right
			case FormulaMul:
				value = left * right
			case FormulaDiv:
				if right == 0 {
					return 0, fmt.Errorf("%w: division par zéro", errInvalidProductivityView)
				}

				value = left / right
			}

			if math.IsNaN(value) || math.IsInf(value, 0) {
				return 0, fmt.Errorf("%w: résultat non fini", errInvalidProductivityView)
			}

			stack = append(stack, value)
		default:
			return 0, fmt.Errorf("%w: opérateur de formule interdit", errInvalidProductivityView)
		}

		if len(stack) > maxFormulaStack {
			return 0, fmt.Errorf("%w: pile de formule trop profonde", errInvalidProductivityView)
		}
	}

	if len(stack) != 1 {
		return 0, fmt.Errorf("%w: formule mal formée", errInvalidProductivityView)
	}

	if math.IsNaN(stack[0]) || math.IsInf(stack[0], 0) {
		return 0, fmt.Errorf("%w: résultat non fini", errInvalidProductivityView)
	}

	return stack[0], nil
}

// EvaluateAmountFormula evaluates formulas over integer cents without converting
// monetary values to floating point.
func EvaluateAmountFormula(expression []FormulaInstruction, values map[string]int64) (int64, error) {
	if len(expression) == 0 || len(expression) > maxFormulaNodes {
		return 0, fmt.Errorf("%w: formule monétaire trop complexe", errInvalidProductivityView)
	}

	stack := make([]int64, 0, maxFormulaStack)

	for _, instruction := range expression {
		switch instruction.Op {
		case FormulaField:
			value, exists := values[instruction.Field]
			if !exists {
				return 0, fmt.Errorf("%w: valeur monétaire absente", errInvalidProductivityView)
			}

			stack = append(stack, value)
		case FormulaConst:
			switch {
			case instruction.AmountConstant != nil:
				stack = append(stack, *instruction.AmountConstant)
			case math.Trunc(instruction.Constant) == instruction.Constant &&
				math.Abs(instruction.Constant) <= maxExactInteger:
				stack = append(stack, int64(instruction.Constant))
			default:
				return 0, fmt.Errorf("%w: constante monétaire imprécise", errInvalidProductivityView)
			}
		case FormulaAdd, FormulaSub:
			if len(stack) < 2 {
				return 0, fmt.Errorf("%w: formule monétaire mal formée", errInvalidProductivityView)
			}

			right, left := stack[len(stack)-1], stack[len(stack)-2]
			stack = stack[:len(stack)-2]

			value, ok := checkedAmountArithmetic(left, right, instruction.Op)
			if !ok {
				return 0, fmt.Errorf("%w: débordement de formule monétaire", errInvalidProductivityView)
			}

			stack = append(stack, value)
		default:
			return 0, fmt.Errorf("%w: opération interdite sur les montants", errInvalidProductivityView)
		}
	}

	if len(stack) != 1 {
		return 0, fmt.Errorf("%w: formule monétaire mal formée", errInvalidProductivityView)
	}

	return stack[0], nil
}

func checkedAmountArithmetic(left, right int64, op FormulaOperator) (int64, bool) {
	if op == FormulaAdd {
		if right > 0 && left > math.MaxInt64-right || right < 0 && left < math.MinInt64-right {
			return 0, false
		}

		return left + right, true
	}

	if right > 0 && left < math.MinInt64+right || right < 0 && left > math.MaxInt64+right {
		return 0, false
	}

	return left - right, true
}
