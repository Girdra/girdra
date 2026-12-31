package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestItemTemplateHTTPAcceptsLeanFields(t *testing.T) {
	server := testRouterWithPurchases(t, &memoryPurchases{})
	defer server.Close()

	response, err := http.Post(
		server.URL+"/api/v1/item-templates",
		"application/json",
		strings.NewReader(`{"workspaceId":"space-1","name":"Visite","itemType":"task",`+
			`"fields":[{"name":"Priorité","type":"select","order":1,"options":["Haute","Basse"]}]}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", response.StatusCode, raw)
	}

	var created itemTemplateResponse
	if err = json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}

	if len(created.Fields) != 1 || created.Fields[0].Name != "Priorité" ||
		created.Fields[0].Type != "select" || len(created.Fields[0].Options) != 2 {
		t.Fatalf("champs perdus: %+v", created.Fields)
	}
}
