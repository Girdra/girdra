package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestGitHubListMappingSavesValidatedWorkflowTransitionRules(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "deployed", Name: "Deployed", Group: productivity.StatusActive},
		{ID: "testing", Name: "A tester", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "acme/girdra",
		Workflows: []github.ActionWorkflow{
			{ID: 10, Name: "Promotion production", State: "active"},
		},
	}

	request, err := http.NewRequest(
		http.MethodPut,
		fixture.server.URL+"/api/v1/connectors/"+fixture.connectorID+"/github/list-mappings",
		strings.NewReader(`{
			"version":1,
			"mappings":{"Acme/girdra":"dev"},
			"statusMappings":{"Acme/girdra":{"open":"testing","closed":"done"}},
			"workflowRules":{"Acme/girdra":[{
				"workflowIds":[10],
				"sourceStatusIds":["deployed","testing"],
				"targetStatusId":"done"
			}]}
		}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("workflow rule mapping response = %d: %s", response.StatusCode, body)
	}

	var mappingResponse struct {
		Mappings []githubListMappingDTO `json:"mappings"`
	}
	if err := json.NewDecoder(response.Body).Decode(&mappingResponse); err != nil {
		t.Fatal(err)
	}

	if len(mappingResponse.Mappings) != 1 ||
		len(mappingResponse.Mappings[0].Workflows) != 1 ||
		mappingResponse.Mappings[0].Workflows[0].ID != 10 ||
		len(mappingResponse.Mappings[0].WorkflowRules) != 1 {
		t.Fatalf("workflow rule mapping response = %+v", mappingResponse)
	}

	saved := fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey]

	rules, err := decodeGitHubWorkflowStatusMappings(saved)
	if err != nil {
		t.Fatal(err)
	}

	if got := rules["acme/girdra"]; len(got) != 1 ||
		!slices.Equal(got[0].SourceStatusIDs, []string{"deployed", "testing"}) ||
		got[0].TargetStatusID != "done" {
		t.Fatalf("saved workflow rules = %+v", got)
	}

	invalidRequest, err := http.NewRequest(
		http.MethodPut,
		fixture.server.URL+"/api/v1/connectors/"+fixture.connectorID+"/github/list-mappings",
		strings.NewReader(`{
			"version":2,
			"mappings":{"Acme/girdra":"dev"},
			"statusMappings":{"Acme/girdra":{"open":"testing","closed":"done"}},
			"workflowRules":{"Acme/girdra":[{
				"workflowIds":[10],
				"sourceStatusIds":["removed-status"],
				"targetStatusId":"done"
			}]}
		}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	invalidRequest.Header.Set("Content-Type", "application/json")

	invalidResponse, err := http.DefaultClient.Do(invalidRequest)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = invalidResponse.Body.Close() }()

	if invalidResponse.StatusCode != http.StatusUnprocessableEntity {
		body, _ := io.ReadAll(invalidResponse.Body)
		t.Fatalf("invalid workflow rule response = %d: %s", invalidResponse.StatusCode, body)
	}

	if fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey] != saved {
		t.Fatal("invalid workflow rule partially changed the connector mapping")
	}
}

func TestGitHubWorkflowRuleCanBePausedAndResumed(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "testing", Name: "A tester", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "acme/girdra",
		Workflows:  []github.ActionWorkflow{{ID: 10, Name: "Production", State: "active"}},
	}

	save := func(version, workflowID int, pause string) (int, string) {
		t.Helper()

		request, err := http.NewRequest(
			http.MethodPut,
			fixture.server.URL+"/api/v1/connectors/"+fixture.connectorID+"/github/list-mappings",
			strings.NewReader(fmt.Sprintf(`{
				"version":%d,
				"repository":"acme/girdra",
				"mappings":{"acme/girdra":"dev"},
				"statusMappings":{"acme/girdra":{"open":"testing","closed":"done"}},
				"workflowRules":{"acme/girdra":[{
					"workflowIds":[%d],"sourceStatusIds":["testing"],"targetStatusId":"done"%s
				}]}
			}`, version, workflowID, pause)),
		)
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}

		return response.StatusCode, string(body)
	}

	// Workflow 99 no longer exists: the pause is accepted, with every setting kept.
	status, body := save(1, 99, `,"paused":true`)
	if status != http.StatusOK || !strings.Contains(body, `"paused":true`) ||
		!strings.Contains(body, `"workflowIds":[99]`) || strings.Contains(body, "workflowRuleError") {
		t.Fatalf("pause = %d: %s", status, body)
	}

	if status, body = save(2, 99, ""); status != http.StatusUnprocessableEntity {
		t.Fatalf("resumed without its workflow = %d: %s", status, body)
	}

	if status, body = save(2, 10, ""); status != http.StatusOK || strings.Contains(body, "paused") {
		t.Fatalf("resume = %d: %s", status, body)
	}

	// A rule stored without the field stays active, and its format does not change.
	saved := fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey]
	if strings.Contains(saved, "paused") {
		t.Fatalf("active rule stored as %s", saved)
	}
}
