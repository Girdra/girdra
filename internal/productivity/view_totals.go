package productivity

import (
	"fmt"
	"sort"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

const maxViewTotalItems = 10_000

// ViewAmountTotal contains exact-cent aggregates for one amount column.
type ViewAmountTotal struct {
	SumCents     int64 `json:"sumCents"`
	AverageCents int64 `json:"averageCents"`
	Count        int   `json:"count"`
}

// ViewTotals is the server-computed footer model for a filtered view.
type ViewTotals struct {
	Total  map[string]ViewAmountTotal            `json:"total"`
	Groups map[string]map[string]ViewAmountTotal `json:"groups"`
}

// AggregateViewAmounts calculates totals for the item IDs currently visible in
// the view. IDs are resolved against the caller's active list before aggregation.
func AggregateViewAmounts(items []Item, itemIDs, columns []string, groupBy string) (ViewTotals, error) {
	ids, columnSet, err := validateViewTotalRequest(itemIDs, columns, groupBy)
	if err != nil {
		return ViewTotals{}, err
	}

	result := ViewTotals{Total: make(map[string]ViewAmountTotal), Groups: make(map[string]map[string]ViewAmountTotal)}
	for column := range columnSet {
		result.Total[column] = ViewAmountTotal{}
	}

	for _, item := range items {
		if _, included := ids[item.ID]; !included || item.ArchivedAt != nil {
			continue
		}

		for column := range columnSet {
			if err = accumulateViewAmount(&result, item, column, groupBy); err != nil {
				return ViewTotals{}, err
			}
		}
	}

	finalizeViewTotals(&result)

	return result, nil
}

func accumulateViewAmount(result *ViewTotals, item Item, column, groupBy string) error {
	fieldID := column[len(customFieldRefPrefix):]

	value, exists := item.Fields[fieldID]
	if !exists || value.Type != FieldAmount || value.Amount == nil {
		return nil
	}

	total, ok := checkedAmountArithmetic(result.Total[column].SumCents, *value.Amount, FormulaAdd)
	if !ok {
		return errViewTotalOverflow
	}

	current := result.Total[column]
	current.SumCents = total
	current.Count++
	result.Total[column] = current

	if groupBy == "" {
		return nil
	}

	group := viewTotalGroup(item, groupBy)
	if result.Groups[group] == nil {
		result.Groups[group] = make(map[string]ViewAmountTotal)
	}

	groupTotal := result.Groups[group][column]

	groupTotal.SumCents, ok = checkedAmountArithmetic(groupTotal.SumCents, *value.Amount, FormulaAdd)
	if !ok {
		return errViewTotalOverflow
	}

	groupTotal.Count++
	result.Groups[group][column] = groupTotal

	return nil
}

func finalizeViewTotals(result *ViewTotals) {
	for column, total := range result.Total {
		if total.Count != 0 {
			total.AverageCents = total.SumCents / int64(total.Count)
			result.Total[column] = total
		}
	}

	for group, totals := range result.Groups {
		for column, total := range totals {
			if total.Count != 0 {
				total.AverageCents = total.SumCents / int64(total.Count)
				totals[column] = total
			}
		}

		result.Groups[group] = totals
	}
}

var errViewTotalOverflow = fmt.Errorf("%w: débordement du total monétaire", domain.ErrInvalid)

func validateViewTotalRequest(
	itemIDs, columns []string,
	groupBy string,
) (map[string]struct{}, map[string]struct{}, error) {
	if len(itemIDs) > maxViewTotalItems || len(columns) > maxConfiguredColumns {
		return nil, nil, fmt.Errorf("%w: agrégat de vue trop volumineux", domain.ErrInvalid)
	}

	if groupBy != "" && groupBy != itemStatusField && groupBy != itemTypeField &&
		groupBy != itemDueAtField && !isCustomFieldRef(groupBy) {
		return nil, nil, fmt.Errorf("%w: regroupement invalide", domain.ErrInvalid)
	}

	ids := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		if id == "" {
			return nil, nil, fmt.Errorf("%w: identifiant d’item vide", domain.ErrInvalid)
		}

		ids[id] = struct{}{}
	}

	columnSet := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		if !isCustomFieldRef(column) {
			return nil, nil, fmt.Errorf("%w: colonne de montant invalide", domain.ErrInvalid)
		}

		columnSet[column] = struct{}{}
	}

	return ids, columnSet, nil
}

func viewTotalGroup(item Item, field string) string {
	var value string

	switch field {
	case "":
		value = ""
	case itemStatusField:
		value = item.Status
	case itemTypeField:
		value = item.Type
	case itemDueAtField:
		if item.DueAt != nil {
			value = item.DueAt.UTC().Format("2006-01-02")
		}
	default:
		if id, ok := strings.CutPrefix(field, customFieldRefPrefix); ok {
			custom := item.Fields[id]
			switch custom.Type {
			case FieldAmount:
				if custom.Amount != nil {
					value = fmt.Sprint(*custom.Amount)
				}
			case FieldNumber:
				if custom.Number != nil {
					value = fmt.Sprint(*custom.Number)
				}
			case FieldDate:
				if custom.Date != nil {
					value = custom.Date.UTC().Format("2006-01-02")
				}
			case FieldSelect:
				value = custom.Option
			case FieldMultiSelect:
				values := append([]string(nil), custom.Options...)
				sort.Strings(values)
				value = strings.Join(values, "\x00")
			case FieldText:
				value = custom.Text
			}
		}
	}

	if value == "" {
		return "(vide)"
	}

	return value
}
