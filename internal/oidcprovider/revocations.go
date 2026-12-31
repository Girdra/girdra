package oidcprovider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"uuid"
)

const (
	RevocationCredential        = "credential"
	RevocationApplicationAccess = "application_access"
	maxRevocationPageSize       = 100
)

var ErrInvalidRevocation = errors.New("invalid OIDC revocation")

// Revocation is an immutable, application- and subject-scoped revocation fact.
// Sequence is monotone within an application/subject feed; clients must only
// advance their cursor and never use a replayed event to undo a later revocation.
type Revocation struct {
	EventID        string     `json:"eventId"`
	ClientKey      string     `json:"client"`
	Subject        string     `json:"subject"`
	GrantID        string     `json:"grantId"`
	Kind           string     `json:"kind"`
	Sequence       int64      `json:"sequence"`
	Version        int64      `json:"revocationVersion"`
	IssuedAt       time.Time  `json:"issuedAt"`
	SigningKeyID   string     `json:"signingKeyId"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	IdempotencyKey string     `json:"-"`
}

type RevocationRepository interface {
	AppendRevocation(context.Context, Revocation) (Revocation, error)
	ListRevocations(context.Context, string, string, int64, int) ([]Revocation, int64, error)
	AcknowledgeRevocation(context.Context, string, string, string, time.Time) error
}

type SignedRevocation struct {
	Revocation
	JWS string `json:"jws"`
}

type RevocationPage struct {
	Events     []SignedRevocation `json:"events"`
	NextCursor int64              `json:"nextCursor"`
	HasMore    bool               `json:"hasMore"`
}

// RevokeCredential persists the immutable fact before it can be pulled by an
// application. A repeated request for the same fact is idempotent.
func (s *Service) RevokeCredential(
	ctx context.Context,
	clientKey, subject, grantID string,
) (Revocation, error) {
	if !validRevocationIdentity(clientKey, subject, grantID) {
		return Revocation{}, ErrInvalidRevocation
	}

	if _, err := s.client(ctx, "app:"+clientKey); err != nil {
		return Revocation{}, ErrInvalidClient
	}

	return s.appendRevocation(ctx, Revocation{
		ClientKey: clientKey, Subject: subject, GrantID: grantID,
		Kind: RevocationCredential, IssuedAt: s.now().UTC(),
	}, RevocationCredential+":"+clientKey+":"+subject+":"+grantID)
}

func (s *Service) RecordApplicationAccessRevocation(
	ctx context.Context,
	clientKey, subject string,
	at time.Time,
) (Revocation, error) {
	if !validRevocationIdentity(clientKey, subject, "application-access") {
		return Revocation{}, ErrInvalidRevocation
	}

	return s.appendRevocation(ctx, Revocation{
		ClientKey: clientKey, Subject: subject,
		GrantID: "application-access", Kind: RevocationApplicationAccess,
		IssuedAt: at.UTC(),
	}, fmt.Sprintf("%s:%s:%s:%d", RevocationApplicationAccess, clientKey, subject, at.UTC().UnixNano()))
}

func (s *Service) Revocations(
	ctx context.Context,
	clientKey, subject string,
	cursor int64,
	limit int,
) (RevocationPage, error) {
	if !validRevocationIdentity(clientKey, subject, "placeholder") || cursor < 0 {
		return RevocationPage{}, ErrInvalidRevocation
	}

	if limit <= 0 {
		limit = 50
	}

	if limit > maxRevocationPageSize {
		limit = maxRevocationPageSize
	}

	repository, ok := s.repository.(RevocationRepository)
	if !ok {
		return RevocationPage{}, ErrInvalidGrant
	}

	values, next, err := repository.ListRevocations(ctx, clientKey, subject, cursor, limit)
	if err != nil {
		return RevocationPage{}, err
	}

	page := RevocationPage{Events: make([]SignedRevocation, 0, len(values)), NextCursor: next}
	for _, value := range values {
		issued := value.IssuedAt.UTC().Unix()
		claims := revocationClaims{
			Issuer: s.Issuer(), Audience: clientKey, Subject: subject,
			EventID: value.EventID, GrantID: value.GrantID, Kind: value.Kind,
			Sequence: value.Sequence, Version: value.Version, IssuedAt: issued,
		}

		jws, keyID, signErr := s.keys.SignWithKeyID(ctx, claims)
		if signErr != nil {
			return RevocationPage{}, signErr
		}

		value.SigningKeyID = keyID
		page.Events = append(page.Events, SignedRevocation{Revocation: value, JWS: jws})
	}

	page.HasMore = len(values) == limit

	return page, nil
}

func (s *Service) AcknowledgeRevocation(
	ctx context.Context,
	clientKey, subject, eventID string,
) error {
	if !validRevocationIdentity(clientKey, subject, eventID) {
		return ErrInvalidRevocation
	}

	repository, ok := s.repository.(RevocationRepository)
	if !ok {
		return ErrInvalidGrant
	}

	return repository.AcknowledgeRevocation(ctx, clientKey, subject, eventID, s.now().UTC())
}

func (s *Service) appendRevocation(
	ctx context.Context,
	value Revocation,
	idempotencyKey string,
) (Revocation, error) {
	repository, ok := s.repository.(RevocationRepository)
	if !ok || s.keys == nil {
		return Revocation{}, ErrInvalidGrant
	}

	value.EventID = uuid.NewV7().String()
	value.SigningKeyID = ""
	digest := sha256.Sum256([]byte(idempotencyKey))
	value.IdempotencyKey = hex.EncodeToString(digest[:])

	return repository.AppendRevocation(ctx, value)
}

func validRevocationIdentity(clientKey, subject, grantID string) bool {
	return clientKey != "" && len(clientKey) <= 128 &&
		subject != "" && len(subject) <= 256 &&
		grantID != "" && len(grantID) <= 256
}

//nolint:tagliatelle // JWT claim names are protocol-defined.
type revocationClaims struct {
	Issuer   string `json:"iss"`
	Audience string `json:"aud"`
	Subject  string `json:"sub"`
	EventID  string `json:"event_id"`
	GrantID  string `json:"grant_id"`
	Kind     string `json:"kind"`
	Sequence int64  `json:"sequence"`
	Version  int64  `json:"revocation_version"`
	IssuedAt int64  `json:"iat"`
}
