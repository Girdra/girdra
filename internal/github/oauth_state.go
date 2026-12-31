package github

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type OAuthState struct {
	Nonce       string `json:"nonce"`
	OwnerID     string `json:"ownerId"`
	ConnectorID string `json:"connectorId"`
	Workspace   string `json:"workspaceId,omitempty"`
	ReturnTo    string `json:"returnTo,omitempty"`
	ExpiresAt   int64  `json:"expiresAt"`
}

func NewOAuthState(
	secret, owner, connectorID, workspace, returnTo string,
	now time.Time,
) (OAuthState, string, error) {
	return newOAuthState(secret, owner, connectorID, workspace, returnTo, now, 10*time.Minute)
}

// NewAppManifestState gives the GitHub App Manifest handshake the one-hour
// lifetime GitHub requires for completing registration.
func NewAppManifestState(
	secret, owner, connectorID, returnTo string,
	now time.Time,
) (OAuthState, string, error) {
	return newOAuthState(secret, owner, connectorID, "", returnTo, now, time.Hour)
}

func newOAuthState(
	secret, owner, connectorID, workspace, returnTo string,
	now time.Time,
	ttl time.Duration,
) (OAuthState, string, error) {
	nonceBytes := make([]byte, 32)
	if _, err := rand.Read(nonceBytes); err != nil {
		return OAuthState{}, "", fmt.Errorf("generate GitHub OAuth nonce: %w", err)
	}

	state := OAuthState{
		Nonce:       base64.RawURLEncoding.EncodeToString(nonceBytes),
		OwnerID:     strings.TrimSpace(owner),
		ConnectorID: strings.TrimSpace(connectorID),
		Workspace:   strings.TrimSpace(workspace),
		ReturnTo:    strings.TrimSpace(returnTo),
		ExpiresAt:   now.UTC().Add(ttl).Unix(),
	}

	encoded, err := encodeState(state, secret)
	if err != nil {
		return OAuthState{}, "", err
	}

	return state, encoded, nil
}

func VerifyOAuthState(
	encoded, secret, nonce string,
	now time.Time,
) (OAuthState, error) {
	parts := strings.Split(encoded, ".")
	if len(parts) != 2 || !hmac.Equal(
		signature([]byte(parts[0]), []byte(secret)),
		decodeSignature(parts[1]),
	) {
		return OAuthState{}, errors.New("invalid GitHub OAuth state")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return OAuthState{}, errors.New("invalid GitHub OAuth state")
	}

	var state OAuthState
	if err := json.Unmarshal(payload, &state); err != nil ||
		state.Nonce == "" ||
		state.OwnerID == "" ||
		state.ConnectorID == "" ||
		state.ExpiresAt < now.UTC().Unix() ||
		nonce == "" ||
		!hmac.Equal([]byte(state.Nonce), []byte(nonce)) {
		return OAuthState{}, errors.New("invalid GitHub OAuth state")
	}

	return state, nil
}

func encodeState(state OAuthState, secret string) (string, error) {
	if strings.TrimSpace(secret) == "" || state.OwnerID == "" {
		return "", errors.New("GitHub OAuth state secret and owner are required")
	}

	payload, err := json.Marshal(state)
	if err != nil {
		return "", err
	}

	encoded := base64.RawURLEncoding.EncodeToString(payload)

	return encoded + "." + hex.EncodeToString(signature([]byte(encoded), []byte(secret))), nil
}

func signature(payload, secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(payload)

	return mac.Sum(nil)
}

func decodeSignature(value string) []byte {
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil
	}

	return decoded
}
