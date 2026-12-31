package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"girdra.dev/girdra/internal/productivity"
)

func TestItemLinksHTTPCreateReciprocalURLValidationAndOptimisticArchive(t *testing.T) {
	server, repository := organizationHTTPServer(t)
	defer server.Close()

	repository.items["item-a"] = productivity.Item{
		ID: "item-a", PublicID: "HS-1", OwnerID: "development@local", ListID: "list-a",
		Type: "task", Title: "Premier", Status: "À faire", Version: 1,
	}
	repository.items["item-b"] = productivity.Item{
		ID: "item-b", PublicID: "HS-2", OwnerID: "development@local", ListID: "list-b",
		Type: "task", Title: "Second", Status: "En cours", Version: 1,
	}
	client := server.Client()

	response, err := client.Post(
		server.URL+"/api/v1/items/item-a/links", "application/json",
		strings.NewReader(`{"kind":"related","targetItemId":"item-b"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("création de relation: statut %d", response.StatusCode)
	}

	var created productivity.ItemLink
	if err = json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if created.Version != 1 || created.Target == nil || created.Target.PublicID != "HS-2" {
		t.Fatalf("réponse de création: %+v", created)
	}

	response, err = client.Get(server.URL + "/api/v1/items/item-b/links")
	if err != nil {
		t.Fatal(err)
	}

	var reciprocal []productivity.ItemLink
	if err = json.NewDecoder(response.Body).Decode(&reciprocal); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if len(reciprocal) != 1 || !reciprocal[0].Inverse || reciprocal[0].TargetItemID != "item-a" {
		t.Fatalf("relation réciproque = %+v", reciprocal)
	}

	response, err = client.Post(
		server.URL+"/api/v1/items/item-b/links/"+created.ID+"/archive",
		"application/json", strings.NewReader(`{"version":1}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("retrait depuis la cible : statut %d", response.StatusCode)
	}

	response, err = client.Get(server.URL + "/api/v1/items/item-a/links/history")
	if err != nil {
		t.Fatal(err)
	}

	var history []productivity.ItemLinkHistory
	if err = json.NewDecoder(response.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if len(history) != 2 || history[0].Action != "created" || history[1].Action != "removed" {
		t.Fatalf("historique HTTP = %+v", history)
	}
}

func TestItemLinksHTTPRejectInvalidExternalURL(t *testing.T) {
	server, repository := organizationHTTPServer(t)
	defer server.Close()

	repository.items["item-a"] = productivity.Item{
		ID: "item-a", OwnerID: "development@local", ListID: "list-a", Type: "task", Title: "Premier",
	}

	response, err := server.Client().Post(
		server.URL+"/api/v1/items/item-a/links", "application/json",
		strings.NewReader(`{"kind":"web","url":"javascript:alert(1)"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("URL invalide acceptée, statut %d", response.StatusCode)
	}
}

func TestItemLinkBadgesHTTPRejectCycleAndCountBlockers(t *testing.T) {
	server, repository := organizationHTTPServer(t)
	defer server.Close()

	for id, publicID := range map[string]string{"item-a": "HS-1", "item-b": "HS-2"} {
		repository.items[id] = productivity.Item{
			ID: id, PublicID: publicID, OwnerID: "development@local", ListID: "list-a",
			Type: "task", Title: publicID, Status: "En cours", Version: 1,
		}
	}

	client := server.Client()

	response, err := client.Post(
		server.URL+"/api/v1/items/item-a/links", "application/json",
		strings.NewReader(`{"kind":"blocks","targetItemId":"item-b"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("création de dépendance: statut %d", response.StatusCode)
	}

	response, err = client.Post(
		server.URL+"/api/v1/items/item-b/links", "application/json",
		strings.NewReader(`{"kind":"blocks","targetItemId":"item-a"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
	if response.StatusCode < http.StatusBadRequest || response.StatusCode >= http.StatusInternalServerError {
		t.Fatalf("cycle accepté: statut %d", response.StatusCode)
	}

	response, err = client.Get(server.URL + "/api/v1/item-link-badges?listId=list-a&itemIds=item-a,item-b")
	if err != nil {
		t.Fatal(err)
	}

	var badges map[string]productivity.ItemLinkBadge
	if err = json.NewDecoder(response.Body).Decode(&badges); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if badges["item-a"] != (productivity.ItemLinkBadge{Blocking: 1}) ||
		badges["item-b"] != (productivity.ItemLinkBadge{BlockedBy: 1}) {
		t.Fatalf("badges = %+v", badges)
	}
}
