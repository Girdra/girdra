package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/credentialgrant"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	oidcGrantRequestsCollection = "oidc_credential_grants"
	credentialGrantRequestKind  = "request"
)

type OIDCCredentialGrantRepository struct {
	collection *mongo.Collection
}

func NewOIDCCredentialGrantRepository(db *Database) *OIDCCredentialGrantRepository {
	return &OIDCCredentialGrantRepository{
		collection: db.DB.Collection(oidcGrantRequestsCollection),
	}
}

type credentialGrantRequestDTO struct {
	Kind                 string     `bson:"kind"`
	ID                   string     `bson:"id"`
	ClientKey            string     `bson:"client_key"`
	Subject              string     `bson:"subject"`
	Email                string     `bson:"email"`
	SessionID            string     `bson:"session_id"`
	RequestedClaims      []string   `bson:"requested_claims"`
	RequestedScopes      []string   `bson:"requested_scopes"`
	RequestedActions     []string   `bson:"requested_actions"`
	RequestedTTLSeconds  int64      `bson:"requested_ttl_seconds"`
	AllowedTTLSeconds    int64      `bson:"allowed_ttl_seconds"`
	CredentialID         string     `bson:"credential_id"`
	CredentialThumbprint string     `bson:"credential_thumbprint"`
	RPID                 string     `bson:"rp_id"`
	RedirectURI          string     `bson:"redirect_uri"`
	State                string     `bson:"state"`
	PolicyVersion        uint64     `bson:"policy_version"`
	CreatedAt            time.Time  `bson:"created_at"`
	ExpiresAt            time.Time  `bson:"expires_at"`
	ApprovalCodeHash     string     `bson:"approval_code_hash,omitempty"`
	ApprovedAt           *time.Time `bson:"approved_at,omitempty"`
	ApprovalConsumedAt   *time.Time `bson:"approval_consumed_at,omitempty"`
	DeniedAt             *time.Time `bson:"denied_at,omitempty"`
}

func (r *OIDCCredentialGrantRepository) CreateRequest(
	ctx context.Context,
	value credentialgrant.Request,
) error {
	_, err := r.collection.InsertOne(ctx, requestToDTO(value))

	return mapError(err)
}

func (r *OIDCCredentialGrantRepository) GetRequest(
	ctx context.Context,
	id string,
) (credentialgrant.Request, error) {
	var value credentialGrantRequestDTO

	err := r.collection.FindOne(ctx, bson.M{
		"kind": credentialGrantRequestKind,
		"id":   id,
	}).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return credentialgrant.Request{}, credentialgrant.ErrNotFound
	}

	if err != nil {
		return credentialgrant.Request{}, mapError(err)
	}

	return requestFromDTO(value), nil
}

func (r *OIDCCredentialGrantRepository) ApproveRequest(
	ctx context.Context,
	id, codeHash string,
	now time.Time,
) (credentialgrant.Request, error) {
	var value credentialGrantRequestDTO

	err := r.collection.FindOneAndUpdate(ctx, bson.M{
		"kind":                 credentialGrantRequestKind,
		"id":                   id,
		"approved_at":          nil,
		"approval_consumed_at": nil,
		"denied_at":            nil,
		"expires_at":           bson.M{"$gt": now.UTC()},
	}, bson.M{"$set": bson.M{
		"approval_code_hash": codeHash,
		"approved_at":        now.UTC(),
	}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return credentialgrant.Request{}, credentialgrant.ErrConflict
	}

	if err != nil {
		return credentialgrant.Request{}, mapError(err)
	}

	return requestFromDTO(value), nil
}

func (r *OIDCCredentialGrantRepository) DenyRequest(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"kind":                 credentialGrantRequestKind,
		"id":                   id,
		"approved_at":          nil,
		"approval_consumed_at": nil,
		"denied_at":            nil,
		"expires_at":           bson.M{"$gt": now.UTC()},
	}, bson.M{"$set": bson.M{"denied_at": now.UTC()}})
	if err != nil {
		return mapError(err)
	}

	if result.ModifiedCount != 1 {
		return credentialgrant.ErrConflict
	}

	return nil
}

func (r *OIDCCredentialGrantRepository) ConsumeApproval(
	ctx context.Context,
	codeHash string,
	now time.Time,
) (credentialgrant.Request, error) {
	var value credentialGrantRequestDTO

	err := r.collection.FindOneAndUpdate(ctx, bson.M{
		"kind":                 credentialGrantRequestKind,
		"approval_code_hash":   codeHash,
		"approved_at":          bson.M{"$ne": nil},
		"approval_consumed_at": nil,
		"denied_at":            nil,
		"expires_at":           bson.M{"$gt": now.UTC()},
	}, bson.M{"$set": bson.M{"approval_consumed_at": now.UTC()}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return credentialgrant.Request{}, credentialgrant.ErrConflict
	}

	if err != nil {
		return credentialgrant.Request{}, mapError(err)
	}

	return requestFromDTO(value), nil
}

func requestToDTO(value credentialgrant.Request) credentialGrantRequestDTO {
	return credentialGrantRequestDTO{
		Kind: credentialGrantRequestKind, ID: value.ID, ClientKey: value.ClientKey,
		Subject: value.Subject, Email: value.Email, SessionID: value.SessionID,
		RequestedClaims:     append([]string{}, value.RequestedClaims...),
		RequestedScopes:     append([]string{}, value.RequestedScopes...),
		RequestedActions:    append([]string{}, value.RequestedActions...),
		RequestedTTLSeconds: value.RequestedTTLSeconds,
		AllowedTTLSeconds:   value.AllowedTTLSeconds,
		CredentialID:        value.CredentialID, CredentialThumbprint: value.CredentialThumbprint,
		RPID:        value.RPID,
		RedirectURI: value.RedirectURI, State: value.State,
		PolicyVersion: value.PolicyVersion,
		CreatedAt:     value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
		ApprovalCodeHash: value.ApprovalCodeHash,
		ApprovedAt:       value.ApprovedAt, ApprovalConsumedAt: value.ApprovalConsumedAt,
		DeniedAt: value.DeniedAt,
	}
}

func requestFromDTO(value credentialGrantRequestDTO) credentialgrant.Request {
	return credentialgrant.Request{
		ID: value.ID, ClientKey: value.ClientKey, Subject: value.Subject,
		Email: value.Email, SessionID: value.SessionID,
		RequestedClaims:     append([]string{}, value.RequestedClaims...),
		RequestedScopes:     append([]string{}, value.RequestedScopes...),
		RequestedActions:    append([]string{}, value.RequestedActions...),
		RequestedTTLSeconds: value.RequestedTTLSeconds,
		AllowedTTLSeconds:   value.AllowedTTLSeconds,
		CredentialID:        value.CredentialID, CredentialThumbprint: value.CredentialThumbprint,
		RPID:        value.RPID,
		RedirectURI: value.RedirectURI, State: value.State,
		PolicyVersion: value.PolicyVersion,
		CreatedAt:     value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
		ApprovalCodeHash: value.ApprovalCodeHash,
		ApprovedAt:       value.ApprovedAt, ApprovalConsumedAt: value.ApprovalConsumedAt,
		DeniedAt: value.DeniedAt,
	}
}
