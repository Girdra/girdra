package api

// The French title and excerpt are intentional: the unaccented query must find them.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestGlobalSearchFindsFrenchTextWithoutAccents(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/v1/search?" + url.Values{
		"q":               {"cafe"},
		"listId":          {"list-1"},
		"type":            {"task"},
		"status":          {"To do"},
		"includeArchived": {"true"},
	}.Encode())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Errorf("close search response: %v", closeErr)
		}
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /search status = %d", response.StatusCode)
	}

	var body []globalSearchResult
	if err = json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if len(body) != 1 || body[0].Item.Title != "Café à acheter" ||
		body[0].Excerpt != "Un café bio" || body[0].Highlight != "café" {
		t.Fatalf("search results = %+v", body)
	}

	want := []string{"cafe", "list-1", "task", "To do", "archived"}
	if len(repo.searchArgs) != len(want) {
		t.Fatalf("search filters = %v, want %v", repo.searchArgs, want)
	}

	for index := range want {
		if repo.searchArgs[index] != want[index] {
			t.Fatalf("search filters = %v, want %v", repo.searchArgs, want)
		}
	}
}

func TestGlobalSearchReturnsPublicIDAndUsesAuthenticatedOwner(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/v1/search?q=hs394")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Errorf("close public-ID search response: %v", closeErr)
		}
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /search by PublicID status = %d", response.StatusCode)
	}

	var body []globalSearchResult
	if err = json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if len(body) != 1 || body[0].Item.PublicID != "HS-394" {
		t.Fatalf("public-ID search results = %+v", body)
	}

	if len(repo.searchArgs) == 0 || repo.searchArgs[0] != "hs394" ||
		repo.searchOwner != "development@local" {
		t.Fatalf("public-ID query/owner = %q/%q", repo.searchArgs[0], repo.searchOwner)
	}
}

func TestGlobalSearchEmptyQueryDoesNotCallRepository(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/v1/search?q=%20%20")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Errorf("close empty-search response: %v", closeErr)
		}
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /search status = %d", response.StatusCode)
	}

	if len(repo.searchArgs) != 0 {
		t.Fatalf("empty search called repository with %v", repo.searchArgs)
	}
}

func TestGlobalSearchRejectsInternalResourceType(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/v1/search?q=needle&type=resource")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Errorf("close resource-search response: %v", closeErr)
		}
	})

	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("GET /search with internal type status = %d, want 422", response.StatusCode)
	}

	if len(repo.searchArgs) != 0 {
		t.Fatalf("internal resource type reached repository: %v", repo.searchArgs)
	}
}
