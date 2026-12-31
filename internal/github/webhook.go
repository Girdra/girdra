package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrInvalidSignature = errors.New("invalid GitHub webhook signature")

// VerifyWebhookSignature validates GitHub's X-Hub-Signature-256 value without
// accepting the legacy SHA-1 header. A missing or malformed header is invalid.
func VerifyWebhookSignature(body []byte, signature, secret string) error {
	const prefix = "sha256="

	signature = strings.TrimSpace(signature)

	secret = strings.TrimSpace(secret)
	if secret == "" || !strings.HasPrefix(signature, prefix) {
		return ErrInvalidSignature
	}

	encoded := strings.TrimPrefix(signature, prefix)

	expected, err := hex.DecodeString(encoded)
	if err != nil || len(expected) != sha256.Size {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))

	_, _ = mac.Write(body)
	if !hmac.Equal(expected, mac.Sum(nil)) {
		return ErrInvalidSignature
	}

	return nil
}

type PullRequestEvent struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
		Owner    struct {
			Login string `json:"login"`
		} `json:"owner"`
		Name string `json:"name"`
	} `json:"repository"`
	PullRequest struct {
		Number  int    `json:"number"`
		NodeID  string `json:"node_id"` //nolint:tagliatelle // GitHub external payload.
		Title   string `json:"title"`
		Body    string `json:"body"`
		State   string `json:"state"`
		Draft   bool   `json:"draft"`
		Merged  bool   `json:"merged"`
		HTMLURL string `json:"html_url"` //nolint:tagliatelle // GitHub external payload.
		Base    struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"` //nolint:tagliatelle // GitHub external payload.
}

type webhookScope struct {
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
	} `json:"repository"`
}

func DecodeWebhookScope(body []byte) (installationID, repository string, err error) {
	var value webhookScope
	if err := json.Unmarshal(body, &value); err != nil {
		return "", "", fmt.Errorf("decode GitHub webhook scope: %w", err)
	}

	if value.Installation.ID < 1 || strings.TrimSpace(value.Repository.FullName) == "" {
		return "", "", errors.New("GitHub webhook scope is incomplete")
	}

	return strconv.FormatInt(value.Installation.ID, 10), value.Repository.FullName, nil
}

func DecodePullRequestEvent(body []byte) (PullRequestEvent, error) {
	var event PullRequestEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return PullRequestEvent{}, fmt.Errorf("decode pull request webhook: %w", err)
	}

	if event.Action == "" || event.Repository.FullName == "" || event.PullRequest.Number < 1 {
		return PullRequestEvent{}, errors.New("pull request webhook is incomplete")
	}

	return event, nil
}
