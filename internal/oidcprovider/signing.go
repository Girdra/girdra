// Package oidcprovider contains application OIDC contracts, kept separate
// from the OAuth MCP client registry and its scopes.
package oidcprovider

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"github.com/NyeKo-ItL/jwt"
)

const (
	SigningRotationPeriod               = 30 * 24 * time.Hour
	accessTokenLifetime                 = 15 * time.Minute
	SigningOverlapWindow                = accessTokenLifetime + time.Minute
	OIDCSigningAlgorithm  jwt.Algorithm = "EdDSA"
	oidcSigningKeyUse                   = "sig"
)

var errSigningStateUnavailable = errors.New("OIDC signing state unavailable")

// SigningKey is private material decrypted by the infrastructure store from
// its versioned secret box; it is never part of a public DTO.
type SigningKey struct {
	ID      string
	Private ed25519.PrivateKey
}

type SigningKeyState struct {
	CurrentID     string
	PreviousID    string
	PreviousUntil time.Time
	RotateAt      time.Time
}

// SigningKeyStore must persist keys and advance the active pointer atomically
// across processes.
type SigningKeyStore interface {
	Current(context.Context, time.Time) (SigningKeyState, []SigningKey, error)
}

// HistoricalSigningKeyStore exposes retained signing material only to
// validate an unexpired signed grant; historical keys are never added to JWKS.
type HistoricalSigningKeyStore interface {
	Retained(context.Context, string) (SigningKey, bool, error)
}

type SigningKeyManager struct {
	store SigningKeyStore
	now   func() time.Time
}

func NewSigningKeyManager(store SigningKeyStore) *SigningKeyManager {
	return &SigningKeyManager{
		store: store,
		now:   func() time.Time { return time.Now().UTC() },
	}
}

// WithClock is used by rotation tests.
func (m *SigningKeyManager) WithClock(clock func() time.Time) *SigningKeyManager {
	m.now = clock

	return m
}

func (m *SigningKeyManager) keys(ctx context.Context) (SigningKeyState, []SigningKey, error) {
	if m.store == nil {
		return SigningKeyState{}, nil, errSigningStateUnavailable
	}

	state, keys, err := m.store.Current(ctx, m.now().UTC())
	if err != nil || state.CurrentID == "" || len(keys) == 0 {
		return SigningKeyState{}, nil, errSigningStateUnavailable
	}

	return state, keys, nil
}

func (m *SigningKeyManager) Sign(ctx context.Context, claims any) (string, error) {
	value, _, err := m.SignWithKeyID(ctx, claims)

	return value, err
}

func (m *SigningKeyManager) SignWithKeyID(ctx context.Context, claims any) (string, string, error) {
	state, keys, err := m.keys(ctx)
	if err != nil {
		return "", "", err
	}

	for _, key := range keys {
		if key.ID == state.CurrentID {
			value, signErr := jwt.Sign(claims, edDSASigner{key: key})

			return value, key.ID, signErr
		}
	}

	return "", "", errSigningStateUnavailable
}

// JWKS returns only public Ed25519 keys. The deprecated JOSE identifier
// EdDSA is emitted for OIDC interoperability and must be allow-listed by
// verifiers.
func (m *SigningKeyManager) JWKS(ctx context.Context) (map[string]any, error) {
	publicKeys, err := m.PublicKeys(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"keys": publicKeys}, nil
}

func (m *SigningKeyManager) PublicKeys(ctx context.Context) ([]jwt.Key, error) {
	state, keys, err := m.keys(ctx)
	if err != nil {
		return nil, err
	}

	publicKeys := make([]jwt.Key, 0, len(keys))
	for _, key := range keys {
		if key.ID != state.CurrentID &&
			(key.ID != state.PreviousID || !m.now().Before(state.PreviousUntil)) {
			continue
		}

		if len(key.Private) != ed25519.PrivateKeySize || key.ID == "" {
			return nil, errSigningStateUnavailable
		}

		public := append(ed25519.PublicKey(nil), key.Private[ed25519.SeedSize:]...)
		publicKey := jwt.FromEd25519PublicKey(public, key.ID)
		publicKey.Use = oidcSigningKeyUse
		publicKey.Alg = string(OIDCSigningAlgorithm)
		publicKeys = append(publicKeys, publicKey)
	}

	return publicKeys, nil
}

func (m *SigningKeyManager) Lookup(ctx context.Context, kid string) (jwt.Key, bool, error) {
	keys, err := m.PublicKeys(ctx)
	if err != nil {
		return jwt.Key{}, false, err
	}

	for _, key := range keys {
		if key.Kid == kid {
			return key, true, nil
		}
	}

	history, ok := m.store.(HistoricalSigningKeyStore)
	if !ok {
		return jwt.Key{}, false, nil
	}

	retained, found, err := history.Retained(ctx, kid)
	if err != nil || !found {
		return jwt.Key{}, false, err
	}

	if retained.ID == "" || len(retained.Private) != ed25519.PrivateKeySize {
		return jwt.Key{}, false, errSigningStateUnavailable
	}

	public := append(ed25519.PublicKey(nil), retained.Private[ed25519.SeedSize:]...)
	key := jwt.FromEd25519PublicKey(public, retained.ID)
	key.Use = oidcSigningKeyUse
	key.Alg = string(OIDCSigningAlgorithm)

	return key, true, nil
}

var _ jwt.KeyProvider = (*SigningKeyManager)(nil)

type edDSASigner struct{ key SigningKey }

func (s edDSASigner) Algorithm() jwt.Algorithm { return OIDCSigningAlgorithm }
func (s edDSASigner) KeyID() string            { return s.key.ID }
func (s edDSASigner) Sign(input []byte) ([]byte, error) {
	if len(s.key.Private) != ed25519.PrivateKeySize || s.key.ID == "" {
		return nil, fmt.Errorf("%w: invalid private key", errSigningStateUnavailable)
	}

	return ed25519.Sign(s.key.Private, input), nil
}
