package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestOrganizationDTOsDecodeSnakeCaseAndBSONLifecycle(t *testing.T) {
	now := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)

	raw, err := bson.Marshal(bson.M{
		"id": "list-1", "owner_id": "owner@example.com", "name": "Achats",
		"description": "Description", "domain": "purchases", "visibility": "private",
		"shared_with": bson.A{}, "provenance": "default_migration", "version": int64(4),
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		t.Fatal(err)
	}

	var list organizationListDTO
	if err = bson.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}

	if list.OwnerID != "owner@example.com" || list.Version != 4 || list.CreatedAt == nil ||
		!list.CreatedAt.Equal(now) || list.Domain != "purchases" {
		t.Fatalf("organization list did not decode the persisted contract: %+v", list)
	}

	raw, err = bson.Marshal(bson.M{
		"id": "item-1", "list_id": "list-1", "owner_id": "owner@example.com",
		"type": "resource", "title": "purchase-1", "order": int32(2),
		"provenance": "follow_up_list:list-1:purchase-1", "version": int64(1),
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		t.Fatal(err)
	}

	var item organizationItemDTO
	if err = bson.Unmarshal(raw, &item); err != nil {
		t.Fatal(err)
	}

	if item.OwnerID != "owner@example.com" || item.ListID != "list-1" || item.Order != 2 ||
		item.Version != 1 || item.CreatedAt == nil || !item.CreatedAt.Equal(now) {
		t.Fatalf("organization item did not decode the persisted contract: %+v", item)
	}
}

func TestOrganizationItemDTOPersistsOptionalParentAndReadsLegacyRoot(t *testing.T) {
	child := productivity.Item{
		ID: "child", OwnerID: "owner", ListID: "list", Type: "task", Title: "Enfant",
		ParentID: "parent", Version: 2,
	}

	encoded, err := bson.Marshal(itemDTO(child))
	if err != nil {
		t.Fatal(err)
	}

	var document bson.M
	if err = bson.Unmarshal(encoded, &document); err != nil {
		t.Fatal(err)
	}

	if document["parent_id"] != "parent" {
		t.Fatalf("parent_id absent du document: %#v", document)
	}

	var decoded organizationItemDTO
	if err = bson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	if got := itemFromDTO(decoded); got.ParentID != "parent" {
		t.Fatalf("parentId was not restored: %+v", got)
	}

	legacy := itemFromDTO(organizationItemDTO{ID: "legacy", ListID: "list", OwnerID: "owner", Type: "task"})
	if legacy.ParentID != "" {
		t.Fatalf("ancien document non racine: %+v", legacy)
	}
}

func TestOrganizationItemDTOPreservesPullRequestBadgePreference(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		value := productivity.Item{
			ID: "item", OwnerID: "owner", ListID: "list", Type: "task",
			ShowPullRequestBadge: enabled,
		}

		encoded, err := bson.Marshal(itemDTO(value))
		if err != nil {
			t.Fatal(err)
		}

		var decoded organizationItemDTO
		if err := bson.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}

		if got := itemFromDTO(decoded).ShowPullRequestBadge; got != enabled {
			t.Fatalf("showPullRequestBadge=%t, want %t", got, enabled)
		}
	}

	legacy := itemFromDTO(organizationItemDTO{ID: "legacy", ListID: "list", OwnerID: "owner"})
	if !legacy.ShowPullRequestBadge {
		t.Fatal("historical items must keep the default pull request display")
	}
}

func TestOrganizationItemDTOPreservesGitHubIssueSourceVersion(t *testing.T) {
	value := productivity.Item{
		ID: "item", OwnerID: "owner", ListID: "list", Type: "task", GitHubIssueSourceVersion: 7,
		GitHubIssueProjectedStatus: "Done",
	}

	encoded, err := bson.Marshal(itemDTO(value))
	if err != nil {
		t.Fatal(err)
	}

	var decoded organizationItemDTO
	if err := bson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	restored := itemFromDTO(decoded)
	if restored.GitHubIssueSourceVersion != 7 || restored.GitHubIssueProjectedStatus != "Done" {
		t.Fatalf("provider projection marker not restored from Mongo: %+v", restored)
	}

	legacy := itemFromDTO(organizationItemDTO{ID: "legacy", OwnerID: "owner", ListID: "list", Type: "task"})
	if legacy.GitHubIssueSourceVersion != 0 {
		t.Fatalf("legacy item has an unexpected source version: %d", legacy.GitHubIssueSourceVersion)
	}
}

func TestOrganizationItemDTOPersistsIdempotencyIntent(t *testing.T) {
	value := productivity.Item{
		ID: "item", OwnerID: "owner", ListID: "list", Type: "task",
		IdempotencyKey:         `["maintenance-setup-v1","template","equipment","contract","2027-04-12T09:00:00Z"]`,
		IdempotencyFingerprint: "intent-sha256",
	}

	encoded, err := bson.Marshal(itemDTO(value))
	if err != nil {
		t.Fatal(err)
	}

	var document bson.M
	if err = bson.Unmarshal(encoded, &document); err != nil {
		t.Fatal(err)
	}

	if document["idempotency_key"] != value.IdempotencyKey {
		t.Fatalf("idempotency_key=%v, want %q", document["idempotency_key"], value.IdempotencyKey)
	}

	if document["idempotency_fingerprint"] != value.IdempotencyFingerprint {
		t.Fatalf(
			"idempotency_fingerprint=%v, want %q",
			document["idempotency_fingerprint"],
			value.IdempotencyFingerprint,
		)
	}

	var decoded organizationItemDTO
	if err = bson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	if restored := itemFromDTO(decoded); restored.IdempotencyKey != value.IdempotencyKey ||
		restored.IdempotencyFingerprint != value.IdempotencyFingerprint {
		t.Fatalf("idempotency key not restored: %+v", restored)
	}

	if legacy := itemFromDTO(organizationItemDTO{ID: "legacy"}); legacy.IdempotencyKey != "" ||
		legacy.IdempotencyFingerprint != "" {
		t.Fatalf("legacy item has unexpected idempotency metadata: %+v", legacy)
	}
}

func TestSavedViewAndDashboardDTOUseSnakeCaseAndPreserveConfiguration(t *testing.T) {
	now := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)
	view := productivity.SavedView{
		ID: "view-1", OwnerID: "owner@example.com", Name: "Achats", Domain: "purchases",
		Sort: "title", GroupBy: "status", Density: "compact", Version: 3, CreatedAt: now, UpdatedAt: now,
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewTable, ListIDs: []string{"list-1"},
			Columns: []productivity.ViewColumn{{Field: "title"}},
			Filters: []productivity.ViewFilter{{Field: "status", Operator: "eq", Values: []string{"open"}}},
			Sorts:   []productivity.ViewSort{{Field: "title", Direction: "asc"}}, Density: "comfortable",
			FilterLogic: "or", ShowEmptyColumns: true,
		},
	}

	raw, err := bson.Marshal(viewDTO(view))
	if err != nil {
		t.Fatal(err)
	}

	var document bson.M
	if err = bson.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}

	showEmpty, lookupErr := bson.Raw(raw).LookupErr("configuration", "show_empty_columns")

	filterLogic, filterLogicErr := bson.Raw(raw).LookupErr("configuration", "filter_logic")
	if document["owner_id"] != view.OwnerID || document["group_by"] != "status" ||
		lookupErr != nil || !showEmpty.Boolean() || filterLogicErr != nil || filterLogic.StringValue() != "or" {
		t.Fatalf("saved view BSON fields are not snake_case: %#v", document)
	}

	var decoded savedViewDTO
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	got := viewFromDTO(decoded)
	if got.Configuration == nil || got.Configuration.Kind != productivity.ViewTable ||
		got.Configuration.Filters[0].Values[0] != "open" || got.Configuration.ListIDs[0] != "list-1" ||
		got.Configuration.FilterLogic != "or" || !got.Configuration.ShowEmptyColumns {
		t.Fatalf("saved view configuration did not round-trip: %+v", got.Configuration)
	}

	amountConstant := int64(42)
	dashboard := productivity.Dashboard{
		ID: "dashboard-1", OwnerID: view.OwnerID, Name: "Suivi", ListIDs: []string{"list-1"},
		Widgets: []productivity.DashboardWidget{{
			ID: "average", Title: "Moyenne", Kind: productivity.WidgetAverage, Field: "order",
			Formula: &productivity.Formula{
				Name: "Rang", ResultType: productivity.FormulaNumber,
				Expression: []productivity.FormulaInstruction{
					{Op: productivity.FormulaField, Field: "order"},
					{Op: productivity.FormulaConst, Type: productivity.FormulaNumber, Constant: 1},
					{Op: productivity.FormulaAdd},
					{Op: productivity.FormulaConst, Type: productivity.FormulaAmount, AmountConstant: &amountConstant},
				},
			},
		}},
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	raw, err = bson.Marshal(dashboardToDTO(dashboard))
	if err != nil {
		t.Fatal(err)
	}

	document = bson.M{}
	if err = bson.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}

	if document["owner_id"] != dashboard.OwnerID || document["list_ids"] == nil {
		t.Fatalf("dashboard BSON fields are not snake_case: %#v", document)
	}

	widget := bson.Raw(raw).Lookup("widgets").Array().Index(0).Document()

	formulaType, formulaTypeErr := widget.LookupErr("formula", "result_type")
	if formulaTypeErr != nil || formulaType.StringValue() != string(productivity.FormulaNumber) {
		t.Fatalf("dashboard formula result key must remain result_type: %s", widget)
	}

	instruction := widget.Lookup("formula").Document().Lookup("expression").Array().Index(3).Document()

	amount, amountErr := instruction.LookupErr("amount_constant")
	if amountErr != nil || amount.Int64() != amountConstant {
		t.Fatalf("dashboard formula constant key must remain amount_constant: %s", instruction)
	}

	var decodedDashboard dashboardDTO
	if err = bson.Unmarshal(raw, &decodedDashboard); err != nil {
		t.Fatal(err)
	}

	gotDashboard := dashboardFromDTO(decodedDashboard)
	if len(gotDashboard.Widgets) != 1 || gotDashboard.Widgets[0].Formula == nil ||
		gotDashboard.Widgets[0].Formula.Expression[0].Field != "order" {
		t.Fatalf("dashboard formula did not round-trip: %+v", gotDashboard.Widgets)
	}
}

func TestSavedViewDTOPreservesNestedFilterExpression(t *testing.T) {
	view := productivity.SavedView{
		ID: "view-filter-expression", OwnerID: "owner@example.com", Name: "Grouped filters",
		Configuration: &productivity.ViewConfiguration{
			Kind:    productivity.ViewTable,
			ListIDs: []string{"list-1"},
			Density: "comfortable",
			FilterExpression: &productivity.ViewFilterExpression{
				Logic: productivity.FilterLogicOr,
				Groups: []productivity.ViewFilterGroup{
					{ID: "group-1", Logic: productivity.FilterLogicAnd, Order: 0},
					{ID: "group-2", Logic: productivity.FilterLogicAnd, Order: 1},
				},
				Filters: []productivity.ViewFilterExpressionFilter{
					{ParentID: "group-1", Order: 0, Field: "status", Operator: "in", Values: []string{"En cours"}},
					{
						ParentID: "group-1",
						Order:    1,
						Field:    "completedAt",
						Operator: "older-than-days",
						Values:   []string{"3"},
					},
					{ParentID: "group-2", Order: 0, Field: "status", Operator: "in", Values: []string{"To do"}},
					{ParentID: "group-2", Order: 1, Field: "dueAt", Operator: "empty"},
				},
			},
		},
	}

	raw, err := bson.Marshal(viewDTO(view))
	if err != nil {
		t.Fatal(err)
	}

	filter := bson.Raw(raw).Lookup("configuration").Document().
		Lookup("filter_expression").Document().
		Lookup("filters").Array().Index(0).Document()
	if filter.Lookup("parent_id").StringValue() != "group-1" {
		t.Fatalf("nested filter parent key must remain parent_id: %s", filter)
	}

	var decoded savedViewDTO
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	got := viewFromDTO(decoded)

	if got.Configuration == nil {
		t.Fatal("saved view configuration missing after BSON round-trip")
	}

	expression := got.Configuration.FilterExpression
	if expression == nil || expression.Logic != productivity.FilterLogicOr ||
		len(expression.Groups) != 2 || len(expression.Filters) != 4 ||
		expression.Groups[0].ID != "group-1" || expression.Filters[1].Values[0] != "3" ||
		expression.Filters[3].Operator != "empty" {
		t.Fatalf("nested filter expression did not round-trip: %+v", expression)
	}
}

func TestOrganizationItemNestedDTOsPreserveHistoricalCamelCaseAndOptionalValues(t *testing.T) {
	archivedAt := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	value := productivity.Item{
		ID: "item-1", OwnerID: "owner-1", ListID: "list-1", Type: "purchase",
		Title: "Historical purchase", Version: 4, ShowPullRequestBadge: true,
		Archive: domain.Archive{ArchivedAt: &archivedAt},
		Fields: map[string]productivity.CustomValue{
			"related": {
				Type: productivity.FieldRelation,
				Relation: &productivity.RelationValue{
					Domain: "item", ID: "related-1",
				},
			},
		},
		Checklists: []productivity.Checklist{{
			ID: "checklist-1", Name: "Preparation",
			Entries: []productivity.ChecklistEntry{{ID: "entry-1", Text: "Appeler", Checked: true}},
		}},
	}

	raw, err := bson.Marshal(itemDTO(value))
	if err != nil {
		t.Fatal(err)
	}

	document := bson.Raw(raw)

	entry := document.Lookup("checklists").Array().Index(0).Document().
		Lookup("entries").Array().Index(0).Document()
	if entry.Lookup("checked").Boolean() != true {
		t.Fatalf("checklist entry did not retain its historical fields: %s", entry)
	}

	field := document.Lookup("fields").Document().Lookup("related").Document()

	relation := field.Lookup("relation").Document()
	if field.Lookup("type").StringValue() != string(productivity.FieldRelation) ||
		relation.Lookup("id").StringValue() != "related-1" {
		t.Fatalf("custom value/relationship BSON shape changed: %s", field)
	}

	if text, lookupErr := field.LookupErr("text"); lookupErr != nil || text.StringValue() != "" {
		t.Fatalf("legacy default BSON mapping must retain empty custom text: %s", field)
	}

	if _, lookupErr := field.LookupErr("number"); lookupErr != nil {
		t.Fatalf("legacy default BSON mapping must retain nil custom pointers: %s", field)
	}

	if label, lookupErr := relation.LookupErr("label"); lookupErr != nil || label.StringValue() != "" {
		t.Fatalf("legacy default BSON mapping must retain empty relation labels: %s", relation)
	}

	if _, lookupErr := relation.LookupErr("available"); lookupErr != nil {
		t.Fatalf("legacy default BSON mapping must retain nil relation availability: %s", relation)
	}

	var decoded organizationItemDTO
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	got := itemFromDTO(decoded)
	if got.Version != value.Version || got.Checklists[0].Entries[0].Checked != true ||
		got.Fields["related"].Relation.ID != "related-1" || got.ArchivedAt == nil ||
		!got.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("nested productivity DTO round-trip changed values: %+v", got)
	}

	legacy, err := bson.Marshal(bson.M{"id": "legacy", "owner_id": "owner-1", "list_id": "list-1"})
	if err != nil {
		t.Fatal(err)
	}

	var old organizationItemDTO
	if err = bson.Unmarshal(legacy, &old); err != nil {
		t.Fatal(err)
	}

	restored := itemFromDTO(old)
	if restored.Checklists != nil || restored.Version != 0 {
		t.Fatalf("absent historical nested fields were not kept absent/zero: %+v", restored)
	}
}

func TestOrganizationListNestedCommandKeepsSnakeCaseAndOmitEmpty(t *testing.T) {
	list := productivity.OrganizationList{
		ID:      "list-1",
		OwnerID: "owner-1",
		Commands: []productivity.ListCommand{
			{ID: "create", Label: "Create", Kind: "create-item", TargetID: "target-1"},
		},
		Statuses: []productivity.ListStatus{{Name: "To do", Group: productivity.StatusActive}},
	}

	raw, err := bson.Marshal(organizationListToDTO(list))
	if err != nil {
		t.Fatal(err)
	}

	command := bson.Raw(raw).Lookup("commands").Array().Index(0).Document()
	if command.Lookup("target_id").StringValue() != "target-1" {
		t.Fatalf("list command target key changed: %s", command)
	}

	if _, exists := command.LookupErr("targetId"); exists == nil {
		t.Fatalf("list command targetId must not replace target_id: %s", command)
	}

	if _, exists := command.LookupErr("item_type"); exists == nil {
		t.Fatalf("empty optional list command field should remain absent: %s", command)
	}

	var decoded organizationListDTO
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	got := organizationListFromDTO(decoded)
	if got.Commands[0].TargetID != "target-1" || got.Statuses[0].Name != "To do" {
		t.Fatalf("organization list nested DTO round-trip changed fields: %+v", got)
	}
}

func TestLegacyViewDensityComfortableIsReadAsCanonicalConfortable(t *testing.T) {
	now := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)

	legacy := savedViewDTO{
		ID: "view-old", OwnerID: "owner@example.com", Name: "Ancienne vue",
		Domain: "purchases", Density: "comfortable", Version: 1,
		CreatedAt: &now, UpdatedAt: &now,
	}
	if got := viewFromDTO(legacy).Density; got != "confortable" {
		t.Fatalf("legacy density normalized to %q, want confortable", got)
	}

	view := productivity.SavedView{Density: "comfortable"}
	if got := viewDTO(view).Density; got != "confortable" {
		t.Fatalf("persisted legacy density = %q, want confortable", got)
	}
}
