package productivity

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The view evaluator below mirrors the web client (frontend/src/lib/listViews.ts),
// so that a view shared alone shows a member the items its owner sees in it.
// Any change to the filters of a view must be made on both sides.

const (
	millisecondsInDay = 24 * 60 * 60 * 1000
	maxDaysFilter     = 36500
)

var (
	filterDayPattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	filterDaysPattern = regexp.MustCompile(`^(0|[1-9]\d{0,4})$`)
	amountPattern     = regexp.MustCompile(`^(-?)(0|[1-9]\d*)(?:[.,](\d{1,2}))?$`)
)

// viewNode is one node of a filter expression: a group or a filter.
type viewNode struct {
	group    bool
	logic    string
	children []viewNode
	filter   ViewFilter
}

// MatchView keeps the items a saved view shows, in their original order:
// the completed filters of its expression and, when set, the closed items hidden.
// closedStatuses are the statuses of the done and closed groups of the list.
// me is the assignee ID of the person who reads the view, for “assigned to me”.
func MatchView(config ViewConfiguration, items []Item, closedStatuses []string, now time.Time, me string) []Item {
	return MatchViewWithVotes(config, items, closedStatuses, now, me, nil)
}

// MatchViewWithVotes is MatchView with the votes of the portal, by item ID, so
// that the filter on the votes applies. Without them (nil) that filter keeps
// every item, since the server of the owner does not know the votes.
func MatchViewWithVotes(
	config ViewConfiguration,
	items []Item,
	closedStatuses []string,
	now time.Time,
	me string,
	votes map[string]int,
) []Item {
	expression := viewExpression(config)
	parents := make(map[string]string, len(items))

	for _, item := range items {
		parents[item.ID] = item.ParentID
	}

	result := make([]Item, 0, len(items))

	for _, item := range items {
		if config.HideClosed && isClosedItem(item, closedStatuses) {
			continue
		}

		if matched, ok := matchNode(item, expression, viewContext{parents, now, me, votes}); ok && !matched {
			continue
		}

		result = append(result, item)
	}

	return result
}

// ClosedStatuses are the statuses of a list that hide an item from a view
// that hides finished items.
func (l OrganizationList) ClosedStatuses() []string {
	statuses := []string{}

	for _, status := range l.EffectiveStatuses() {
		if status.Group.IsFinal() {
			statuses = append(statuses, status.Name)
		}
	}

	return statuses
}

func isClosedItem(item Item, closedStatuses []string) bool {
	status := viewItemStatus(item)

	return slices.Contains(closedStatuses, status) || (status == "" && item.CompletedAt != nil)
}

// viewExpression rebuilds the filter tree of a view; without an expression
// the flat filters are joined by the filter logic.
func viewExpression(config ViewConfiguration) viewNode {
	if config.FilterExpression == nil {
		root := viewNode{group: true, logic: config.FilterLogic}
		for _, filter := range config.Filters {
			root.children = append(root.children, viewNode{filter: filter})
		}

		return root
	}

	saved := config.FilterExpression

	type child struct {
		order int
		node  *viewNode
		id    string
	}

	children := map[string][]child{}

	for _, group := range saved.Groups {
		node := &viewNode{group: true, logic: group.Logic}
		children[group.ParentID] = append(children[group.ParentID], child{group.Order, node, group.ID})
	}

	for _, filter := range saved.Filters {
		node := &viewNode{filter: ViewFilter{Field: filter.Field, Operator: filter.Operator, Values: filter.Values}}
		children[filter.ParentID] = append(children[filter.ParentID], child{order: filter.Order, node: node})
	}

	seen := map[string]bool{}

	var populate func(node *viewNode, id string)

	populate = func(node *viewNode, id string) {
		if seen[id] {
			return
		}

		seen[id] = true
		ordered := children[id]
		sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })

		for _, entry := range ordered {
			if entry.node.group {
				populate(entry.node, entry.id)
			}

			node.children = append(node.children, *entry.node)
		}
	}

	root := viewNode{group: true, logic: saved.Logic}
	populate(&root, "")

	return root
}

// matchNode evaluates a node; ok is false when it holds no completed filter,
// so that it filters nothing.
// viewContext is what a filter needs beyond the item: the parents of the
// list, the time, and who reads the view.
type viewContext struct {
	parents map[string]string
	now     time.Time
	me      string
	votes   map[string]int
}

func matchNode(item Item, node viewNode, context viewContext) (matched, ok bool) {
	if !node.group {
		if !IsCompleteViewFilter(node.filter) {
			return false, false
		}

		return matchesViewFilter(item, node.filter, context), true
	}

	anyMatch, all, count := false, true, 0

	for _, child := range node.children {
		result, childOK := matchNode(item, child, context)
		if !childOK {
			continue
		}

		count++
		anyMatch = anyMatch || result
		all = all && result
	}

	if count == 0 {
		return false, false
	}

	if node.logic == FilterLogicOr {
		return anyMatch, true
	}

	return all, true
}

func firstValue(filter ViewFilter) string {
	if len(filter.Values) == 0 {
		return ""
	}

	return filter.Values[0]
}

// IsCompleteViewFilter reports whether a filter has what it needs to filter;
// a filter being edited filters nothing.
func IsCompleteViewFilter(filter ViewFilter) bool {
	value := firstValue(filter)

	switch filter.Field {
	case itemTitleField, filterParentID, filterParentType, filterDepth, filterDescendants, portalVotesField:
		return strings.TrimSpace(value) != ""
	case itemStatusField, itemTypeField:
		return len(filter.Values) > 0
	case itemAssigneesField:
		return filter.Operator == filterEmpty || filter.Operator == filterNotEmpty || len(filter.Values) > 0
	case itemDueAtField:
		return filter.Operator == filterEmpty || filter.Operator == filterNotEmpty ||
			filterDayPattern.MatchString(value)
	case filterCompletedAt:
		return completeCompletedAtFilter(filter.Operator, value)
	case filterHasParent, filterIsParent:
		return len(filter.Values) == 1 && (value == filterTrue || value == filterFalse)
	default:
		if !strings.HasPrefix(filter.Field, customFieldRefPrefix) {
			return false
		}

		if filter.Operator == filterEmpty || filter.Operator == filterNotEmpty {
			return true
		}

		return slices.ContainsFunc(filter.Values, func(v string) bool { return strings.TrimSpace(v) != "" })
	}
}

func completeCompletedAtFilter(operator, value string) bool {
	switch operator {
	case filterBefore, filterAfter:
		return filterDayPattern.MatchString(value)
	case filterOlderThanDays, filterNewerThanDays:
		if !filterDaysPattern.MatchString(value) {
			return false
		}

		days, err := strconv.Atoi(value)

		return err == nil && days <= maxDaysFilter
	default:
		return false
	}
}

func viewItemTitle(item Item) string {
	if item.Source != nil && item.Source.Title != "" {
		return item.Source.Title
	}

	return item.Title
}

func viewItemStatus(item Item) string {
	if item.Source != nil && item.Source.Status != "" {
		return item.Source.Status
	}

	return item.Status
}

func viewItemDueDay(item Item) string {
	if item.Source != nil && item.Source.Date != nil {
		return utcDay(item.Source.Date)
	}

	return utcDay(item.DueAt)
}

func utcDay(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}

	return value.UTC().Format(time.DateOnly)
}

func matchesViewFilter(item Item, filter ViewFilter, context viewContext) bool {
	value, parents := firstValue(filter), context.parents

	switch filter.Field {
	case itemTitleField:
		return strings.Contains(strings.ToLower(viewItemTitle(item)), strings.ToLower(value))
	case portalVotesField:
		// Without the votes of the portal the filter keeps every item: the client of the owner
		// applies it, and a view shared with a member shows them all.
		if context.votes == nil {
			return true
		}

		minimum, err := strconv.Atoi(value)

		return err == nil && context.votes[item.ID] >= minimum
	case itemStatusField:
		return slices.Contains(filter.Values, viewItemStatus(item))
	case itemTypeField:
		return slices.Contains(filter.Values, item.Type)
	case itemDueAtField:
		return matchesDay(viewItemDueDay(item), filter.Operator, value)
	case filterCompletedAt:
		return matchesCompletedAt(item.CompletedAt, filter.Operator, value, context.now)
	case filterHasParent:
		return (item.ParentID != "") == (value == filterTrue)
	case filterIsParent:
		return item.IsParent == (value == filterTrue)
	case filterParentID:
		return item.ParentID == value
	case filterParentType:
		return item.ParentType == value
	case filterDepth:
		depth, err := strconv.ParseFloat(value, 64)

		return err == nil && float64(item.Depth) == depth
	case filterDescendants:
		seen := map[string]bool{}
		for id := item.ParentID; id != "" && !seen[id]; id = parents[id] {
			if id == value {
				return true
			}

			seen[id] = true
		}

		return false
	case itemAssigneesField:
		return matchesAssignees(item.Assignees, filter, context.me)
	default:
		return matchesCustomFieldFilter(item, filter)
	}
}

// matchesAssignees keeps the items assigned to one of the chosen members;
// AssigneeMe is the person who reads the view.
func matchesAssignees(assignees []string, filter ViewFilter, me string) bool {
	switch filter.Operator {
	case filterEmpty:
		return len(assignees) == 0
	case filterNotEmpty:
		return len(assignees) > 0
	default:
		return slices.ContainsFunc(filter.Values, func(value string) bool {
			if value == AssigneeMe {
				value = me
			}

			return value != "" && slices.Contains(assignees, value)
		})
	}
}

func matchesDay(day, operator, value string) bool {
	switch operator {
	case filterEmpty:
		return day == ""
	case filterNotEmpty:
		return day != ""
	case filterBefore:
		return day != "" && day < value
	case filterAfter:
		return day != "" && day > value
	case filterOn:
		return day == value
	default:
		return true
	}
}

func matchesCompletedAt(completedAt *time.Time, operator, value string, now time.Time) bool {
	if completedAt == nil || completedAt.IsZero() {
		return false
	}

	if operator == filterBefore || operator == filterAfter {
		return matchesDay(utcDay(completedAt), operator, value)
	}

	days, err := strconv.Atoi(value)
	if err != nil || days < 0 {
		return false
	}

	age := now.Sub(*completedAt).Milliseconds()
	threshold := int64(days) * millisecondsInDay

	switch operator {
	case filterOlderThanDays:
		return age > threshold
	case filterNewerThanDays:
		return age < threshold
	default:
		return true
	}
}

// customValueTexts are the texts a custom value is compared with.
func customValueTexts(value *CustomValue) []string {
	if value == nil {
		return nil
	}

	switch value.Type {
	case FieldSelect, FieldRelation:
		if value.Option != "" {
			return []string{value.Option}
		}
	case FieldMultiSelect, FieldTags:
		return value.Options
	case FieldText:
		if value.Text != "" {
			return []string{value.Text}
		}
	case FieldNumber:
		if value.Number != nil {
			return []string{strconv.FormatFloat(*value.Number, 'f', -1, 64)}
		}
	case FieldAmount:
		if value.Amount != nil {
			return []string{formatCents(*value.Amount)}
		}
	case FieldCheckbox:
		if value.Checkbox != nil && *value.Checkbox {
			return []string{filterTrue}
		}
	case FieldDate:
		if day := utcDay(value.Date); day != "" {
			return []string{day}
		}
	case FieldPullRequest:
	}

	return nil
}

func formatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}

	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// amountFilterCents reads an amount typed in a filter, in cents.
func amountFilterCents(value string) (int64, bool) {
	match := amountPattern.FindStringSubmatch(strings.Join(strings.Fields(value), ""))
	if match == nil {
		return 0, false
	}

	units, err := strconv.ParseInt(match[2], 10, 64)
	if err != nil {
		return 0, false
	}

	fraction := match[3]
	for len(fraction) < 2 {
		fraction += "0"
	}

	part, _ := strconv.ParseInt(fraction, 10, 64)

	cents := units*100 + part
	if match[1] == "-" {
		cents = -cents
	}

	return cents, true
}

func matchesCustomFieldFilter(item Item, filter ViewFilter) bool {
	if !strings.HasPrefix(filter.Field, customFieldRefPrefix) {
		return true
	}

	var fieldValue *CustomValue
	if value, ok := item.Fields[strings.TrimPrefix(filter.Field, customFieldRefPrefix)]; ok {
		fieldValue = &value
	}

	texts := customValueTexts(fieldValue)
	value := firstValue(filter)

	switch filter.Operator {
	case filterEmpty:
		return len(texts) == 0
	case filterNotEmpty:
		return len(texts) > 0
	case filterContains:
		needle := strings.ToLower(value)

		return slices.ContainsFunc(
			texts,
			func(text string) bool { return strings.Contains(strings.ToLower(text), needle) },
		)
	case filterEq, filterIn:
		return matchesFieldValues(fieldValue, texts, filter.Values)
	case filterBefore:
		return slices.ContainsFunc(texts, func(text string) bool { return text < value })
	case filterAfter:
		return slices.ContainsFunc(texts, func(text string) bool { return text > value })
	case filterOn:
		return slices.Contains(texts, value)
	default:
		return true
	}
}

func matchesFieldValues(fieldValue *CustomValue, texts, values []string) bool {
	// An unchecked box has no text: “No” matches it.
	if slices.Contains(values, filterFalse) && len(texts) == 0 {
		return true
	}

	if fieldValue != nil && fieldValue.Type == FieldAmount {
		if fieldValue.Amount == nil {
			return false
		}

		return slices.ContainsFunc(values, func(value string) bool {
			cents, ok := amountFilterCents(value)

			return ok && cents == *fieldValue.Amount
		})
	}

	return slices.ContainsFunc(texts, func(text string) bool { return slices.Contains(values, text) })
}
