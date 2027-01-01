package listtransfer

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestDecodePreservesListItemsAndLimitations(t *testing.T) {
	// A House export can contain French status labels; they are user data.
	input := Bundle{
		Format: Format, Version: Version,
		List: productivity.OrganizationList{
			ID: "source-list", OwnerID: "owner", Name: "Work", ItemPrefix: "HS",
			Statuses: []productivity.ListStatus{{ID: "todo", Name: "À faire", Group: productivity.StatusActive}},
		},
		Settings: ListSettings{TagOptions: []string{"Tag"}, StandardPriorityDefault: "Haute"},
		Fields:   []productivity.FieldDefinition{},
		Types:    []productivity.TaskType{}, Templates: []productivity.ItemTemplate{},
		Views: []productivity.SavedView{},
		Items: []productivity.Item{
			{
				ID:       "child",
				OwnerID:  "owner",
				ListID:   "source-list",
				PublicID: "HS-12",
				ParentID: "parent",
				Title:    "Child",
			},
			{ID: "parent", OwnerID: "owner", ListID: "source-list", PublicID: "HS-2", Title: "Parent"},
		},
		Limitations: []string{"comments", "attachments"},
	}

	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if bundle.List.ItemPrefix != "HS" || bundle.List.Statuses[0].Name != "À faire" ||
		bundle.Settings.StandardPriorityDefault != "Haute" || bundle.Items[0].PublicID != "HS-12" ||
		bundle.Items[0].ParentID != "parent" || len(bundle.Limitations) != 2 {
		t.Fatalf("decoded bundle = %+v", bundle)
	}
}

func TestDecodeRejectsUnsupportedAndInconsistentBundles(t *testing.T) {
	valid := `{"format":"girdra.list","version":1,"list":{"ID":"list","OwnerID":"owner","ItemPrefix":"HS"},"settings":{},"fields":[],"types":[],"templates":[],"views":[],"items":[{"ID":"a","OwnerID":"owner","ListID":"list","PublicID":"HS-1"}],"limitations":[]}`

	tests := map[string]string{
		"unknown format":  strings.Replace(valid, "girdra.list", "other", 1),
		"unknown version": strings.Replace(valid, `"version":1`, `"version":2`, 1),
		"unknown field":   strings.Replace(valid, `"version":1`, `"version":1,"unexpected":true`, 1),
		"noncanonical ID": strings.Replace(valid, "HS-1", "hs-1", 1),
		"wrong list":      strings.Replace(valid, `"ListID":"list"`, `"ListID":"other"`, 1),
		"wrong owner":     strings.Replace(valid, `"OwnerID":"owner","ListID"`, `"OwnerID":"other","ListID"`, 1),
		"missing items": strings.Replace(
			valid,
			`"items":[{"ID":"a","OwnerID":"owner","ListID":"list","PublicID":"HS-1"}],`,
			"",
			1,
		),
		"null limitations": strings.Replace(valid, `"limitations":[]`, `"limitations":null`, 1),
		"trailing content": valid + `{}`,
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(input)); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("error = %v, want invalid", err)
			}
		})
	}
}

func TestDecodeRejectsOversizeWithoutParsing(t *testing.T) {
	_, err := Decode(strings.NewReader(strings.Repeat("x", MaxBundleBytes+1)))
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("error = %v, want invalid", err)
	}
}
