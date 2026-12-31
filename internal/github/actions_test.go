package github

import (
	"testing"
	"time"
)

func TestDecodeActionRun(t *testing.T) {
	payload := []byte(
		`{"action":"completed","repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":4200,"name":"CI","run_number":42,"run_attempt":2,"event":"pull_request","head_branch":"feature/actions","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/42","actor":{"login":"alex"},"created_at":"2026-11-20T10:00:00Z","updated_at":"2026-11-20T10:02:00Z","head_sha":"abcdef123456"}}`,
	)

	run, ok := DecodeActionRun(payload, "acme/girdra")
	if !ok {
		t.Fatal("expected workflow run to decode")
	}

	if run.ID != 4200 || run.RunNumber != 42 || run.Attempt != 2 || run.Conclusion != "success" ||
		run.Actor != "alex" {
		t.Fatalf("unexpected projection: %+v", run)
	}

	if run.CreatedAt.IsZero() || run.UpdatedAt.IsZero() || run.UpdatedAt.Location().String() != "UTC" {
		t.Fatalf("expected UTC timestamps, got %+v", run)
	}
}

func TestDecodeActionRunRejectsOtherRepositoryAndMalformedPayload(t *testing.T) {
	for _, payload := range [][]byte{
		[]byte(`not-json`),
		[]byte(`{"repository":{"full_name":"other/repo"},"workflow_run":{"id":1,"run_number":1}}`),
		[]byte(`{"repository":{"full_name":"org/repo"},"workflow_run":{"id":1,"run_number":0}}`),
	} {
		if _, ok := DecodeActionRun(payload, "org/repo"); ok {
			t.Fatalf("payload unexpectedly decoded: %s", payload)
		}
	}
}

func TestDecodeActionRunRejectsNonGitHubURL(t *testing.T) {
	payload := []byte(
		`{"repository":{"full_name":"org/repo"},"workflow_run":{"id":1,"run_number":1,"html_url":"https://example.invalid/run"}}`,
	)
	if _, ok := DecodeActionRun(payload, "org/repo"); ok {
		t.Fatal("expected non-GitHub run URL to be rejected")
	}
}

func TestActionRunsFromWebhooksKeepsLatestDeliveryPerRunAndAllowedRepository(t *testing.T) {
	older := []byte(
		`{"repository":{"full_name":"org/repo"},"workflow_run":{"id":7,"run_number":1,"status":"in_progress","html_url":"https://github.com/org/repo/actions/runs/7","updated_at":"2026-11-20T10:00:00Z"}}`,
	)
	newer := []byte(
		`{"repository":{"full_name":"org/repo"},"workflow_run":{"id":7,"run_number":1,"status":"completed","conclusion":"success","html_url":"https://github.com/org/repo/actions/runs/7","updated_at":"2026-11-20T10:05:00Z"}}`,
	)
	otherRepo := []byte(
		`{"repository":{"full_name":"other/repo"},"workflow_run":{"id":8,"run_number":2,"status":"completed","html_url":"https://github.com/other/repo/actions/runs/8"}}`,
	)
	events := []WebhookEvent{
		{Event: "workflow_run", Repository: "org/repo", Payload: older},
		{Event: "workflow_run", Repository: "org/repo", Payload: newer},
		{Event: "workflow_run", Repository: "other/repo", Payload: otherRepo},
		{Event: "pull_request", Repository: "org/repo", Payload: newer},
	}

	runs := ActionRunsFromWebhooks(events, []string{"org/repo"})
	if len(runs) != 1 || runs[0].ID != 7 || runs[0].Status != "completed" || runs[0].Conclusion != "success" {
		t.Fatalf("unexpected run projection: %+v", runs)
	}

	if runs[0].UpdatedAt.Location() != time.UTC {
		t.Fatalf("updatedAt must be UTC: %s", runs[0].UpdatedAt.Location())
	}
}
