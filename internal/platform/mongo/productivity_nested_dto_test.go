package mongo

import (
	"reflect"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestProductivityNestedMongoDTOsCoverEveryDomainField(t *testing.T) {
	pairs := []struct {
		name   string
		source reflect.Type
		target reflect.Type
	}{
		{"resource reference", reflect.TypeOf(productivity.ResourceRef{}), reflect.TypeOf(resourceRefDTO{})},
		{"relation value", reflect.TypeOf(productivity.RelationValue{}), reflect.TypeOf(relationValueDTO{})},
		{"custom value", reflect.TypeOf(productivity.CustomValue{}), reflect.TypeOf(customValueDTO{})},
		{"checklist entry", reflect.TypeOf(productivity.ChecklistEntry{}), reflect.TypeOf(checklistEntryDTO{})},
		{"checklist", reflect.TypeOf(productivity.Checklist{}), reflect.TypeOf(checklistDTO{})},
		{"list command", reflect.TypeOf(productivity.ListCommand{}), reflect.TypeOf(listCommandDTO{})},
		{"list status", reflect.TypeOf(productivity.ListStatus{}), reflect.TypeOf(listStatusDTO{})},
		{"status set", reflect.TypeOf(productivity.StatusSet{}), reflect.TypeOf(statusSetDTO{})},
		{"dashboard widget", reflect.TypeOf(productivity.DashboardWidget{}), reflect.TypeOf(dashboardWidgetDTO{})},
		{"formula", reflect.TypeOf(productivity.Formula{}), reflect.TypeOf(formulaDTO{})},
		{
			"formula instruction",
			reflect.TypeOf(productivity.FormulaInstruction{}),
			reflect.TypeOf(formulaInstructionDTO{}),
		},
		{"view column", reflect.TypeOf(productivity.ViewColumn{}), reflect.TypeOf(viewColumnDTO{})},
		{"view filter", reflect.TypeOf(productivity.ViewFilter{}), reflect.TypeOf(viewFilterDTO{})},
		{
			"view filter expression",
			reflect.TypeOf(productivity.ViewFilterExpression{}),
			reflect.TypeOf(viewFilterExpressionDTO{}),
		},
		{"view filter group", reflect.TypeOf(productivity.ViewFilterGroup{}), reflect.TypeOf(viewFilterGroupDTO{})},
		{
			"view expression filter",
			reflect.TypeOf(productivity.ViewFilterExpressionFilter{}),
			reflect.TypeOf(viewFilterExpressionFilterDTO{}),
		},
		{"view sort", reflect.TypeOf(productivity.ViewSort{}), reflect.TypeOf(viewSortDTO{})},
		{
			"view configuration",
			reflect.TypeOf(productivity.ViewConfiguration{}),
			reflect.TypeOf(viewConfigurationDTO{}),
		},
		{"view location", reflect.TypeOf(productivity.ViewLocation{}), reflect.TypeOf(viewLocationDTO{})},
	}

	for _, pair := range pairs {
		t.Run(pair.name, func(t *testing.T) {
			sourceFields := exportedFieldNames(pair.source)

			targetFields := exportedFieldNames(pair.target)
			if !reflect.DeepEqual(sourceFields, targetFields) {
				t.Fatalf("DTO fields %v do not cover domain fields %v", targetFields, sourceFields)
			}
		})
	}
}

func exportedFieldNames(value reflect.Type) []string {
	names := make([]string, 0, value.NumField())
	for i := range value.NumField() {
		field := value.Field(i)
		if field.PkgPath == "" {
			names = append(names, field.Name)
		}
	}

	return names
}

func TestItemTemplateNestedFieldDefinitionsPreserveHistoricalEmbeddedArchive(t *testing.T) {
	archivedAt := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	template := productivity.ItemTemplate{
		ID: "template-1", OwnerID: "owner-1", WorkspaceID: "workspace-1", Name: "Task",
		Fields: []productivity.FieldDefinition{{
			ID: "field-1", ListID: "list-1", OwnerID: "owner-1", Name: "Amount",
			Type:    productivity.FieldAmount,
			Default: &productivity.CustomValue{Type: productivity.FieldAmount},
			Archive: domain.Archive{ArchivedAt: &archivedAt},
		}},
	}

	raw, err := bson.Marshal(itemTemplateToDocument(template))
	if err != nil {
		t.Fatal(err)
	}

	field := bson.Raw(raw).Lookup("fields").Array().Index(0).Document()

	archive := field.Lookup("archive").Document()
	if !archive.Lookup("archivedat").Time().UTC().Equal(archivedAt) {
		t.Fatalf("nested field archive BSON shape changed: %s", field)
	}

	if _, err := field.LookupErr("archived_at"); err == nil {
		t.Fatalf("nested field archive must retain its historical default key: %s", field)
	}

	var decoded itemTemplateDocument
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	restored := itemTemplateFromDocument(decoded)
	if len(restored.Fields) != 1 || restored.Fields[0].ArchivedAt == nil ||
		!restored.Fields[0].ArchivedAt.Equal(archivedAt) {
		t.Fatalf("nested field archive did not round-trip: %+v", restored.Fields)
	}
}
