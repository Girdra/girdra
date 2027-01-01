package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/productivity"
)

func TestItemCommentsHTTPCRUDAndSearch(t *testing.T) {
	server, repository := organizationHTTPServer(t)
	defer server.Close()

	repository.items["item-1"] = productivity.Item{
		ID: "item-1", OwnerID: "development@local", ListID: "list-1",
		Type: "task", Title: "Comment test", Status: "To do", Version: 1,
	}

	request := func(method, path, body string, target any) int {
		t.Helper()

		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		req.Header.Set("Content-Type", "application/json")

		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			_ = response.Body.Close()
		}()

		if target != nil {
			if err = json.NewDecoder(response.Body).Decode(target); err != nil {
				t.Fatal(err)
			}
		}

		return response.StatusCode
	}

	var created productivity.ItemComment

	status := request(
		http.MethodPost,
		"/api/v1/items/item-1/comments",
		`{"body":"**Markdown** commentaire"}`,
		&created,
	)
	if status != http.StatusOK {
		t.Fatalf("HTTP creation: status %d, comment=%+v", status, created)
	}

	if created.Version != 1 || created.Author != "development@local" {
		t.Fatalf("created comment is incorrect: %+v", created)
	}

	var second productivity.ItemComment

	status = request(
		http.MethodPost,
		"/api/v1/items/item-1/comments",
		`{"body":"**Markdown** second comment"}`,
		&second,
	)
	if status != http.StatusOK {
		t.Fatalf("HTTP creation of the second comment: status %d", status)
	}

	var results productivity.ItemCommentPage

	status = request(
		http.MethodGet,
		"/api/v1/items/item-1/comments?q=markdown&limit=1",
		"",
		&results,
	)
	if status != http.StatusOK || len(results.Items) != 1 || results.NextCursor == "" {
		t.Fatalf("HTTP search: status %d, results=%+v", status, results)
	}

	var nextPage productivity.ItemCommentPage

	status = request(
		http.MethodGet,
		"/api/v1/items/item-1/comments?q=markdown&cursor="+results.NextCursor+"&limit=1",
		"",
		&nextPage,
	)
	if status != http.StatusOK || len(nextPage.Items) != 0 {
		t.Fatalf("pagination HTTP: statut %d, page=%+v", status, nextPage)
	}

	var updated productivity.ItemComment

	path := "/api/v1/items/item-1/comments/" + created.ID

	status = request(http.MethodPut, path, `{"body":"Updated","version":1}`, &updated)
	if status != http.StatusOK || updated.Version != 2 {
		t.Fatalf("HTTP update: status %d, comment=%+v", status, updated)
	}

	status = request(http.MethodPost, path+"/archive", `{"version":2}`, nil)
	if status != http.StatusOK {
		t.Fatalf("archivage HTTP: statut %d", status)
	}
}
