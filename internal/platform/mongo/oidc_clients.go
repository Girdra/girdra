package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const oauthKindOIDCClient = "oidc_client"

type OIDCClientRepository struct{ collection *mongo.Collection }

func NewOIDCClientRepository(db *Database) *OIDCClientRepository {
	return &OIDCClientRepository{collection: db.DB.Collection(oauthCollection)}
}

type oidcClientDTO struct {
	Kind                  string                       `bson:"kind"`
	ID                    string                       `bson:"id"`
	Key                   string                       `bson:"key"`
	Name                  string                       `bson:"name"`
	RedirectURIs          []string                     `bson:"redirect_uris"`
	ApplicationRoles      []string                     `bson:"application_roles,omitempty"`
	RoleMappings          map[string]string            `bson:"role_mappings,omitempty"`
	CredentialGrantPolicy oidcCredentialGrantPolicyDTO `bson:"credential_grant_policy,omitempty"`
	Version               uint64                       `bson:"version"`
	CreatedAt             time.Time                    `bson:"created_at"`
	ArchivedAt            *time.Time                   `bson:"archived_at,omitempty"`
}

type oidcCredentialGrantPolicyDTO struct {
	MaxTTLSeconds     int64    `bson:"max_ttl_seconds,omitempty"`
	RevocationVersion uint64   `bson:"revocation_version,omitempty"`
	AllowedRPIDs      []string `bson:"allowed_rp_ids,omitempty"`
	AllowedClaims     []string `bson:"allowed_claims,omitempty"`
	AllowedScopes     []string `bson:"allowed_scopes,omitempty"`
	AllowedActions    []string `bson:"allowed_actions,omitempty"`
}

func oidcCredentialGrantPolicyDocument(v oidcclient.CredentialGrantPolicy) oidcCredentialGrantPolicyDTO {
	return oidcCredentialGrantPolicyDTO{
		MaxTTLSeconds: v.MaxTTLSeconds, RevocationVersion: v.RevocationVersion,
		AllowedRPIDs:   append([]string{}, v.AllowedRPIDs...),
		AllowedClaims:  append([]string{}, v.AllowedClaims...),
		AllowedScopes:  append([]string{}, v.AllowedScopes...),
		AllowedActions: append([]string{}, v.AllowedActions...),
	}
}

func (v oidcCredentialGrantPolicyDTO) policy() oidcclient.CredentialGrantPolicy {
	return oidcclient.CredentialGrantPolicy{
		MaxTTLSeconds: v.MaxTTLSeconds, RevocationVersion: v.RevocationVersion,
		AllowedRPIDs:   append([]string{}, v.AllowedRPIDs...),
		AllowedClaims:  append([]string{}, v.AllowedClaims...),
		AllowedScopes:  append([]string{}, v.AllowedScopes...),
		AllowedActions: append([]string{}, v.AllowedActions...),
	}
}

func toOIDCDTO(v oidcclient.Client) oidcClientDTO {
	return oidcClientDTO{
		Kind: oauthKindOIDCClient, ID: v.ID, Key: v.Key, Name: v.Name,
		RedirectURIs: v.RedirectURIs, ApplicationRoles: append([]string{}, v.ApplicationRoles...),
		RoleMappings:          cloneOIDCRoleMappings(v.RoleMappings),
		CredentialGrantPolicy: oidcCredentialGrantPolicyDocument(v.CredentialGrantPolicy),
		Version:               v.Version,
		CreatedAt:             v.CreatedAt.UTC(), ArchivedAt: v.ArchivedAt,
	}
}

func fromOIDCDTO(v oidcClientDTO) oidcclient.Client {
	return oidcclient.Client{
		ID: v.ID, Key: v.Key, Name: v.Name, RedirectURIs: v.RedirectURIs,
		ApplicationRoles:      append([]string{}, v.ApplicationRoles...),
		RoleMappings:          cloneOIDCRoleMappings(v.RoleMappings),
		CredentialGrantPolicy: v.CredentialGrantPolicy.policy(),
		Version:               v.Version, CreatedAt: v.CreatedAt.UTC(), ArchivedAt: v.ArchivedAt,
	}
}

func cloneOIDCRoleMappings(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}

	return result
}

func (r *OIDCClientRepository) Create(ctx context.Context, v oidcclient.Client) error {
	_, err := r.collection.InsertOne(ctx, toOIDCDTO(v))
	if errors.Is(mapError(err), domain.ErrConflict) {
		return oidcclient.ErrConflict
	}

	return err
}

func (r *OIDCClientRepository) List(ctx context.Context) ([]oidcclient.Client, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"kind": oauthKindOIDCClient},
		options.Find().SetSort(bson.D{{Key: "key", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() { _ = cursor.Close(ctx) }()

	out := make([]oidcclient.Client, 0)

	for cursor.Next(ctx) {
		var doc oidcClientDTO
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}

		out = append(out, fromOIDCDTO(doc))
	}

	return out, cursor.Err()
}

func (r *OIDCClientRepository) Get(ctx context.Context, key string) (oidcclient.Client, error) {
	var doc oidcClientDTO

	err := r.collection.FindOne(ctx, bson.M{"kind": oauthKindOIDCClient, "key": key}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return oidcclient.Client{}, oidcclient.ErrNotFound
	}

	if err != nil {
		return oidcclient.Client{}, err
	}

	return fromOIDCDTO(doc), nil
}

func (r *OIDCClientRepository) Save(
	ctx context.Context, value oidcclient.Client, version uint64,
) (oidcclient.Client, error) {
	now := time.Now().UTC()

	changes := bson.M{
		"name": value.Name, "redirect_uris": value.RedirectURIs,
		"application_roles":       append([]string{}, value.ApplicationRoles...),
		"role_mappings":           cloneOIDCRoleMappings(value.RoleMappings),
		"credential_grant_policy": oidcCredentialGrantPolicyDocument(value.CredentialGrantPolicy),
		"version":                 version + 1,
	}
	if value.ArchivedAt != nil {
		changes["archived_at"] = now
	}

	result := r.collection.FindOneAndUpdate(ctx,
		bson.M{
			"kind": oauthKindOIDCClient, "key": value.Key,
			"version": version, "archived_at": nil,
		},
		bson.M{"$set": changes},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)

	var doc oidcClientDTO
	if err := result.Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return oidcclient.Client{}, oidcclient.ErrConflict
		}

		return oidcclient.Client{}, err
	}

	return fromOIDCDTO(doc), nil
}
