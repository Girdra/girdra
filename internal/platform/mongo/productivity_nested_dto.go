package mongo

import (
	"reflect"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

// The following DTOs capture the BSON keys of values nested inside the
// productivity repository documents. Keeping these tags here leaves the
// product model independent from Mongo while preserving the deployed shape.
type (
	resourceRefDTO struct {
		Domain string `bson:"domain"`
		ID     string `bson:"id"`
	}
	relationValueDTO struct {
		Domain    string `bson:"domain"`
		ID        string `bson:"id"`
		Label     string `bson:"label"`
		Available *bool  `bson:"available"`
		Archived  *bool  `bson:"archived"`
	}
	customValueDTO struct {
		Type     productivity.FieldType `bson:"type"`
		Text     string                 `bson:"text"`
		Number   *float64               `bson:"number"`
		Amount   *int64                 `bson:"amount"`
		Date     *time.Time             `bson:"date"`
		Checkbox *bool                  `bson:"checkbox"`
		Option   string                 `bson:"option"`
		Options  []string               `bson:"options"`
		Relation *relationValueDTO      `bson:"relation"`
	}
	templateArchiveDTO struct {
		ArchivedAt *time.Time `bson:"archivedat"`
	}
	templateFieldDefinitionDTO struct {
		ID         string                 `bson:"id"`
		ListID     string                 `bson:"listid"`
		OwnerID    string                 `bson:"ownerid"`
		Name       string                 `bson:"name"`
		Type       productivity.FieldType `bson:"type"`
		Order      int                    `bson:"order"`
		Default    *customValueDTO        `bson:"default"`
		Validation map[string]string      `bson:"validation"`
		Options    []string               `bson:"options"`
		Provenance string                 `bson:"provenance"`
		Version    uint64                 `bson:"version"`
		Archive    templateArchiveDTO     `bson:"archive"`
		CreatedAt  time.Time              `bson:"createdat"`
		UpdatedAt  time.Time              `bson:"updatedat"`
	}
	checklistEntryDTO struct {
		ID      string `bson:"id"`
		Text    string `bson:"text"`
		Checked bool   `bson:"checked"`
	}
	checklistDTO struct {
		ID      string              `bson:"id"`
		Name    string              `bson:"name"`
		Entries []checklistEntryDTO `bson:"entries"`
	}
	listCommandDTO struct {
		ID       string `bson:"id"`
		Label    string `bson:"label"`
		Kind     string `bson:"kind"`
		TargetID string `bson:"target_id,omitempty"`
		ItemType string `bson:"item_type,omitempty"`
		Shortcut string `bson:"shortcut,omitempty"`
		Archived bool   `bson:"archived,omitempty"`
	}
	listStatusDTO struct {
		ID    string                   `bson:"id"`
		Name  string                   `bson:"name"`
		Color string                   `bson:"color,omitempty"`
		Group productivity.StatusGroup `bson:"group"`
	}
	statusSetDTO struct {
		ID       string          `bson:"id"`
		Name     string          `bson:"name"`
		Statuses []listStatusDTO `bson:"statuses"`
	}
	dashboardWidgetDTO struct {
		ID      string                  `bson:"id"`
		Title   string                  `bson:"title"`
		Kind    productivity.WidgetKind `bson:"kind"`
		Field   string                  `bson:"field,omitempty"`
		Formula *formulaDTO             `bson:"formula,omitempty"`
	}
	formulaDTO struct {
		Name       string                   `bson:"name"`
		ResultType productivity.FormulaType `bson:"result_type"`
		Expression []formulaInstructionDTO  `bson:"expression"`
	}
	formulaInstructionDTO struct {
		Op             productivity.FormulaOperator `bson:"op"`
		Field          string                       `bson:"field,omitempty"`
		Type           productivity.FormulaType     `bson:"type,omitempty"`
		Constant       float64                      `bson:"constant,omitempty"`
		AmountConstant *int64                       `bson:"amount_constant,omitempty"`
	}
	viewColumnDTO struct {
		Field string `bson:"field"`
		Label string `bson:"label,omitempty"`
	}
	viewFilterDTO struct {
		Field    string   `bson:"field"`
		Operator string   `bson:"operator"`
		Values   []string `bson:"values"`
	}
	viewFilterExpressionDTO struct {
		Logic   string                          `bson:"logic"`
		Groups  []viewFilterGroupDTO            `bson:"groups,omitempty"`
		Filters []viewFilterExpressionFilterDTO `bson:"filters,omitempty"`
	}
	viewFilterGroupDTO struct {
		ID       string `bson:"id"`
		ParentID string `bson:"parent_id,omitempty"`
		Logic    string `bson:"logic"`
		Order    int    `bson:"order"`
	}
	viewFilterExpressionFilterDTO struct {
		ParentID string   `bson:"parent_id,omitempty"`
		Order    int      `bson:"order"`
		Field    string   `bson:"field"`
		Operator string   `bson:"operator"`
		Values   []string `bson:"values,omitempty"`
	}
	viewSortDTO struct {
		Field     string `bson:"field"`
		Direction string `bson:"direction"`
	}
	viewConfigurationDTO struct {
		Kind             productivity.ViewKind    `bson:"kind"`
		ListIDs          []string                 `bson:"list_ids"`
		Columns          []viewColumnDTO          `bson:"columns"`
		Filters          []viewFilterDTO          `bson:"filters"`
		FilterLogic      string                   `bson:"filter_logic,omitempty"`
		FilterExpression *viewFilterExpressionDTO `bson:"filter_expression,omitempty"`
		Sorts            []viewSortDTO            `bson:"sorts"`
		GroupBy          string                   `bson:"group_by,omitempty"`
		Density          string                   `bson:"density"`
		Children         string                   `bson:"children,omitempty"`
		HideClosed       bool                     `bson:"hide_closed,omitempty"`
		VisibleStatuses  []string                 `bson:"visible_statuses,omitempty"`
		ShowEmptyColumns bool                     `bson:"show_empty_columns,omitempty"`
	}
	viewLocationDTO struct {
		Level string `bson:"level"`
		ID    string `bson:"id"`
	}
)

func templateFieldsToDocuments(values []productivity.FieldDefinition) []templateFieldDefinitionDTO {
	result := convertBSONModel[[]productivity.FieldDefinition, []templateFieldDefinitionDTO](values)
	for i := range values {
		result[i].Archive = templateArchiveDTO{ArchivedAt: values[i].ArchivedAt}
	}

	return result
}

func templateFieldsFromDocuments(values []templateFieldDefinitionDTO) []productivity.FieldDefinition {
	result := convertBSONModel[[]templateFieldDefinitionDTO, []productivity.FieldDefinition](values)
	for i := range values {
		result[i].ArchivedAt = values[i].Archive.ArchivedAt
	}

	return result
}

func convertBSONModel[Source any, Target any](source Source) Target {
	targetType := reflect.TypeOf((*Target)(nil)).Elem()
	target := reflect.New(targetType).Elem()
	copyBSONModel(reflect.ValueOf(source), target)

	converted, ok := target.Interface().(Target)
	if !ok {
		panic("Mongo BSON DTO conversion produced an unexpected target type")
	}

	return converted
}

func copyBSONModel(source, target reflect.Value) {
	if !source.IsValid() || !target.IsValid() {
		return
	}

	if target.Kind() == reflect.Interface {
		if source.Type().AssignableTo(target.Type()) {
			target.Set(source)
		} else if target.NumMethod() == 0 {
			target.Set(source)
		}

		return
	}

	if source.Type().AssignableTo(target.Type()) {
		target.Set(source)

		return
	}

	if target.Kind() == reflect.Pointer {
		copyBSONPointer(source, target)

		return
	}

	if source.Kind() == reflect.Pointer {
		if source.IsNil() {
			return
		}

		copyBSONModel(source.Elem(), target)

		return
	}

	switch target.Kind() {
	case reflect.Struct:
		copyBSONStruct(source, target)
	case reflect.Slice:
		copyBSONSlice(source, target)
	case reflect.Map:
		copyBSONMap(source, target)
	default:
		if source.Type().ConvertibleTo(target.Type()) {
			target.Set(source.Convert(target.Type()))
		}
	}
}

func copyBSONPointer(source, target reflect.Value) {
	if source.Kind() == reflect.Pointer && source.IsNil() {
		return
	}

	target.Set(reflect.New(target.Type().Elem()))

	if source.Kind() == reflect.Pointer {
		copyBSONModel(source.Elem(), target.Elem())

		return
	}

	copyBSONModel(source, target.Elem())
}

func copyBSONStruct(source, target reflect.Value) {
	if source.Kind() != reflect.Struct {
		return
	}

	for i := range target.NumField() {
		field := target.Type().Field(i)
		if field.PkgPath != "" {
			continue
		}

		sourceField := source.FieldByName(field.Name)
		if sourceField.IsValid() && sourceField.CanInterface() && target.Field(i).CanSet() {
			copyBSONModel(sourceField, target.Field(i))
		}
	}
}

func copyBSONSlice(source, target reflect.Value) {
	if source.Kind() != reflect.Slice || source.IsNil() {
		return
	}

	result := reflect.MakeSlice(target.Type(), source.Len(), source.Len())
	for i := range source.Len() {
		copyBSONModel(source.Index(i), result.Index(i))
	}

	target.Set(result)
}

func copyBSONMap(source, target reflect.Value) {
	if source.Kind() != reflect.Map || source.IsNil() {
		return
	}

	result := reflect.MakeMapWithSize(target.Type(), source.Len())

	iterator := source.MapRange()
	for iterator.Next() {
		key := reflect.New(target.Type().Key()).Elem()
		copyBSONModel(iterator.Key(), key)

		value := reflect.New(target.Type().Elem()).Elem()
		copyBSONModel(iterator.Value(), value)
		result.SetMapIndex(key, value)
	}

	target.Set(result)
}
