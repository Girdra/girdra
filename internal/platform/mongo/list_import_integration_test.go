package mongo

import (
	"os"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/listtransfer"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestImportHouseListKeepsPublicIDsAndHierarchy(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	file, err := os.Open("../../listtransfer/testdata/house-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	bundle, err := listtransfer.Decode(file)
	if err != nil {
		t.Fatal(err)
	}

	const owner = "import-owner"

	repository := NewProductivityRepository(db)
	clock := domain.UTCClock{}
	organization := productivity.NewOrganizationService(repository, clock)
	importer := listtransfer.NewImporter(organization, productivity.NewConfigurationService(repository, clock))

	result, err := importer.Import(ctx, owner, bundle)
	if err != nil {
		t.Fatalf("import = %+v, %v", result, err)
	}

	if result.Items != 2 || result.Fields != 1 {
		t.Fatalf("result = %+v", result)
	}

	child, err := organization.GetItemByPublicID(ctx, owner, "HS-30")
	if err != nil {
		t.Fatal(err)
	}

	parent, err := organization.GetItemByPublicID(ctx, owner, "HS-12")
	if err != nil || child.ParentID != parent.ID || child.ListID != result.ListID {
		t.Fatalf("child = %+v, parent = %+v, %v", child, parent, err)
	}

	for id := range child.Fields {
		if id == "field" || id == "standard:priority:list" {
			t.Fatalf("field ID was not remapped: %+v", child.Fields)
		}
	}

	if value, ok := child.Fields["standard:priority:"+result.ListID]; !ok || value.Option != "Haute" {
		t.Fatalf("standard priority was not kept on the new list: %+v", child.Fields)
	}

	next, err := organization.CreateItem(ctx, owner, result.ListID, productivity.Item{
		Type: "task", Title: "Next", ItemPrefix: "HS",
	})
	if err != nil || next.PublicID != "HS-31" {
		t.Fatalf("next item = %+v, %v; want HS-31", next, err)
	}

	if _, err = importer.Import(ctx, owner, bundle); err == nil {
		t.Fatal("second import of the same public IDs must fail before writing")
	}
}
