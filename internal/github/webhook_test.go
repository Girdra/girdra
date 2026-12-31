package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifyWebhookSignature(t *testing.T) {
	body := []byte(`{"action":"closed"}`)
	secret := "webhook-secret"
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if err := VerifyWebhookSignature(body, signature, secret); err != nil {
		t.Fatal(err)
	}

	if err := VerifyWebhookSignature(body, signature, "wrong"); err == nil {
		t.Fatal("wrong secret was accepted")
	}
}

func TestDecodePullRequestEvent(t *testing.T) {
	event, err := DecodePullRequestEvent([]byte(`{
		"action": "closed",
		"installation": {"id": 42},
		"repository": {
			"id": 7,
			"full_name": "Acme/girdra",
			"owner": {"login": "Acme"},
			"name": "girdra"
		},
		"pull_request": {
			"number": 363,
			"title": "Live updates",
			"body": "Closes #353",
			"state": "closed",
			"merged": true,
			"html_url": "https://github.com/Acme/girdra/pull/363",
			"base": {"ref": "main"}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	if event.Repository.FullName != "Acme/girdra" ||
		event.PullRequest.Number != 363 ||
		!event.PullRequest.Merged {
		t.Fatalf("decoded event = %#v", event)
	}
}

func TestDecodeWebhookScope(t *testing.T) {
	installation, repository, err := DecodeWebhookScope([]byte(`{
		"installation": {"id": 42},
		"repository": {"full_name": "Acme/girdra"}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	if installation != "42" || repository != "Acme/girdra" {
		t.Fatalf("scope = %q/%q", installation, repository)
	}
}
