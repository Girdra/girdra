// Package turnstile checks the answer of a Cloudflare Turnstile challenge. The
// challenge is an optional anti-spam step of the request form of the portal: the
// browser solves it, and only the server, with the secret key, can verify it.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultVerifyURL is the verification endpoint of Cloudflare.
	DefaultVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	verifyTimeout    = 5 * time.Second
	maxTokenLength   = 2048
	maxAnswerBytes   = 16 << 10
)

// ErrUnavailable is returned when the answer could not be verified at all, as
// opposed to being verified and refused.
var ErrUnavailable = errors.New("turnstile: verification unavailable")

// Verifier verifies the answer of a challenge with the secret key.
type Verifier struct {
	secret string
	url    string
	client *http.Client
}

// New returns a verifier that calls the endpoint of Cloudflare.
func New(secret string) *Verifier {
	return &Verifier{secret: secret, url: DefaultVerifyURL, client: &http.Client{Timeout: verifyTimeout}}
}

// WithURL points the verifier to another endpoint, for the tests.
func (v *Verifier) WithURL(value string) *Verifier {
	v.url = value

	return v
}

// Verify reports whether the token is a valid, unused answer. The address of
// the visitor is sent along when known. A token that is empty or too long is
// refused without a call. An error means the answer could not be checked.
func (v *Verifier) Verify(ctx context.Context, token, address string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenLength {
		return false, nil
	}

	form := url.Values{"secret": {v.secret}, "response": {token}}
	if address != "" {
		form.Set("remoteip", address)
	}

	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, ErrUnavailable
	}

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := v.client.Do(request)
	if err != nil {
		return false, ErrUnavailable
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return false, ErrUnavailable
	}

	var answer struct {
		Success bool `json:"success"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(nil, response.Body, maxAnswerBytes)).Decode(&answer); err != nil {
		return false, ErrUnavailable
	}

	return answer.Success, nil
}
