package mongo

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	oauthCollection          = "oauth"
	oauthKindClient          = "client"
	oauthKindCode            = "code"
	oauthKindAccessToken     = "access"
	oauthKindRefreshToken    = "refresh"
	oauthKindAuthRefresh     = "auth_refresh"
	oauthKindRevokedFamily   = "revoked_family"
	oauthKindGrantGeneration = "grant_generation"
)

type OAuthRepository struct{ collection *mongo.Collection }

func NewOAuthRepository(db *Database) *OAuthRepository {
	return &OAuthRepository{collection: db.DB.Collection(oauthCollection)}
}

func (r *OAuthRepository) CreateClient(
	ctx context.Context,
	v mcpauth.Client,
) error {
	// Bound public registrations across all application replicas. The counter
	// is never decremented: existing client identities must not be reused.
	const counterID = "mcp-public-registration-counter"

	limits := r.collection.Database().Collection("oauth_registration_limits")

	_, e := limits.UpdateOne(
		ctx,
		bson.M{"_id": counterID},
		bson.M{
			"$setOnInsert": bson.M{"count": 0},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if e != nil {
		return mapError(e)
	}

	var counter struct {
		Count int `bson:"count"`
	}

	e = limits.FindOneAndUpdate(ctx, bson.M{"_id": counterID, "count": bson.M{"$lt": 1024}},
		bson.M{"$inc": bson.M{"count": 1}}).Decode(&counter)
	if errors.Is(e, mongo.ErrNoDocuments) {
		return mcpauth.ErrInvalidRequest
	}

	if e != nil {
		return mapError(e)
	}

	_, e = r.collection.InsertOne(
		ctx,
		oauthClientDTO{
			Kind:         oauthKindClient,
			ID:           v.ID,
			Name:         v.Name,
			RedirectURIs: v.RedirectURIs,
			CreatedAt:    v.CreatedAt.UTC(),
			ArchivedAt:   v.ArchivedAt,
		},
	)

	return mapError(e)
}

func (r *OAuthRepository) GetClient(
	ctx context.Context,
	id string,
) (mcpauth.Client, error) {
	var d oauthClientDTO

	e := r.collection.FindOne(ctx, bson.M{"kind": oauthKindClient, "id": id}).
		Decode(&d)

	return mcpauth.Client{
		ID:           d.ID,
		Name:         d.Name,
		RedirectURIs: d.RedirectURIs,
		CreatedAt:    d.CreatedAt.UTC(),
		ArchivedAt:   d.ArchivedAt,
	}, mapError(e)
}

func (r *OAuthRepository) CreateCode(
	ctx context.Context,
	v mcpauth.Code,
) error {
	_, e := r.collection.InsertOne(ctx, toCode(v))

	return mapError(e)
}

func (r *OAuthRepository) ConsumeCode(
	ctx context.Context,
	hash string,
	now time.Time,
	binding mcpauth.CodeBinding,
) (mcpauth.Code, error) {
	var d oauthCodeDTO

	e := r.collection.FindOneAndUpdate(ctx, bson.M{"kind": oauthKindCode, "hash": hash, "archived_at": nil, "expires_at": bson.M{"$gt": now}, "client_id": binding.ClientID, "redirect_uri": binding.RedirectURI, "resource": binding.Resource, "challenge": binding.Challenge}, bson.M{"$set": bson.M{"archived_at": now}}).
		Decode(&d)
	if e != nil {
		return mcpauth.Code{}, mcpauth.ErrInvalidGrant
	}

	return fromCode(d), nil
}

func (r *OAuthRepository) CreateTokens(
	ctx context.Context,
	a mcpauth.Token,
	refresh *mcpauth.Token,
) error {
	generation, err := r.CurrentGrantGeneration(ctx, a.Subject, a.ClientID)
	if err != nil || generation != a.GrantGeneration {
		return mcpauth.ErrInvalidGrant
	}

	if refresh != nil && (refresh.GrantGeneration != a.GrantGeneration ||
		refresh.FamilyID != a.FamilyID || refresh.ClientID != a.ClientID ||
		refresh.Subject != a.Subject) {
		return mcpauth.ErrInvalidGrant
	}

	docs := []any{toToken(a)}
	if refresh != nil {
		docs = append(docs, toToken(*refresh))
	}

	_, e := r.collection.InsertMany(ctx, docs)
	if e != nil {
		return mapError(e)
	}

	generation, err = r.CurrentGrantGeneration(ctx, a.Subject, a.ClientID)
	if err != nil || generation != a.GrantGeneration {
		_, _ = r.collection.UpdateMany(ctx, bson.M{
			"kind":      bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}},
			"family_id": a.FamilyID, "archived_at": nil,
		}, bson.M{"$set": bson.M{"archived_at": time.Now().UTC()}})

		return mcpauth.ErrInvalidGrant
	}

	return nil
}

func (r *OAuthRepository) GetAccessToken(
	ctx context.Context,
	hash string,
	now time.Time,
) (mcpauth.Token, error) {
	var d oauthTokenDTO

	e := r.collection.FindOne(ctx, bson.M{"hash": hash, "kind": oauthKindAccessToken, "archived_at": nil, "expires_at": bson.M{"$gt": now}}).
		Decode(&d)
	if e != nil {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	token := fromToken(d)

	revoked, err := r.familyRevoked(ctx, token.FamilyID)
	if err != nil || revoked {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	generation, err := r.CurrentGrantGeneration(ctx, token.Subject, token.ClientID)
	if err != nil || generation != token.GrantGeneration {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	return token, nil
}

func (r *OAuthRepository) RotateRefresh(
	ctx context.Context,
	hash string,
	now time.Time,
	a, n mcpauth.Token,
) (mcpauth.Token, error) {
	var old oauthTokenDTO

	e := r.collection.FindOne(ctx, bson.M{"hash": hash, "kind": oauthKindRefreshToken}).
		Decode(&old)
	if e != nil {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	if revoked, err := r.familyRevoked(ctx, old.FamilyID); err != nil || revoked {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	generation, err := r.CurrentGrantGeneration(ctx, old.Subject, old.ClientID)
	if err != nil || generation != old.GrantGeneration {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	if old.ArchivedAt != nil {
		_, _ = r.collection.UpdateMany(
			ctx,
			bson.M{
				"kind": bson.M{
					"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken},
				},
				"family_id":   old.FamilyID,
				"archived_at": nil,
			},
			bson.M{"$set": bson.M{"archived_at": now}},
		)

		return mcpauth.Token{}, mcpauth.ErrReuseDetected
	}

	if !old.ExpiresAt.After(now) || old.ClientID != a.ClientID ||
		old.Resource != a.Resource {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	scopes := old.Scopes
	if len(a.Scopes) > 0 {
		for _, s := range a.Scopes {
			if !has(old.Scopes, s) {
				return mcpauth.Token{}, mcpauth.ErrInvalidScope
			}
		}

		scopes = a.Scopes
	}

	a.Subject, a.FamilyID, a.Scopes = old.Subject, old.FamilyID, scopes
	n.Subject, n.FamilyID, n.Scopes = old.Subject, old.FamilyID, scopes
	a.GrantGeneration, n.GrantGeneration = old.GrantGeneration, old.GrantGeneration

	res, e := r.collection.UpdateOne(
		ctx,
		bson.M{"kind": oauthKindRefreshToken, "hash": hash, "archived_at": nil},
		bson.M{"$set": bson.M{"archived_at": now}},
	)
	if e != nil || res.ModifiedCount != 1 {
		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	if _, e = r.collection.InsertMany(ctx, []any{toToken(a), toToken(n)}); e != nil {
		_, _ = r.collection.UpdateMany(
			ctx,
			bson.M{
				"kind": bson.M{
					"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken},
				},
				"family_id":   old.FamilyID,
				"archived_at": nil,
			},
			bson.M{"$set": bson.M{"archived_at": now}},
		)

		return mcpauth.Token{}, e
	}

	currentGeneration, generationErr := r.CurrentGrantGeneration(ctx, old.Subject, old.ClientID)
	if generationErr != nil || currentGeneration != old.GrantGeneration {
		_, _ = r.collection.UpdateMany(
			ctx,
			bson.M{"family_id": old.FamilyID, "archived_at": nil},
			bson.M{"$set": bson.M{"archived_at": now.UTC()}},
		)

		return mcpauth.Token{}, mcpauth.ErrInvalidGrant
	}

	return a, nil
}

func (r *OAuthRepository) Revoke(
	ctx context.Context,
	hash string,
	now time.Time,
) error {
	var d oauthTokenDTO

	e := r.collection.FindOne(ctx, bson.M{"kind": bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}}, "hash": hash}).
		Decode(&d)
	if errors.Is(e, mongo.ErrNoDocuments) {
		return nil
	}

	if e != nil {
		return e
	}

	if err := r.markFamilyRevoked(ctx, d.FamilyID, d.Subject, d.ClientID, now); err != nil {
		return err
	}

	_, e = r.collection.UpdateMany(
		ctx,
		bson.M{
			"kind": bson.M{
				"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken},
			},
			"family_id":   d.FamilyID,
			"archived_at": nil,
		},
		bson.M{"$set": bson.M{"archived_at": now}},
	)

	return e
}

func (r *OAuthRepository) ListAuthorizedClients(
	ctx context.Context,
	subject string,
	now time.Time,
) ([]mcpauth.AuthorizedClient, error) {
	cursor, err := r.collection.Find(ctx, bson.M{
		"kind":    bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}},
		"subject": subject, "archived_at": nil, "expires_at": bson.M{"$gt": now.UTC()},
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	type grant struct {
		scopes map[string]struct{}
	}

	grants := make(map[string]grant)
	generations := make(map[string]uint64)

	for cursor.Next(ctx) {
		var value oauthTokenDTO
		if err := cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		revoked, err := r.familyRevoked(ctx, value.FamilyID)
		if err != nil {
			return nil, err
		}

		if revoked {
			continue
		}

		generation, known := generations[value.ClientID]
		if !known {
			generation, err = r.CurrentGrantGeneration(ctx, subject, value.ClientID)
			if err != nil {
				return nil, err
			}

			generations[value.ClientID] = generation
		}

		if generation != value.GrantGeneration {
			continue
		}

		current := grants[value.ClientID]
		if current.scopes == nil {
			current.scopes = make(map[string]struct{})
		}

		for _, scope := range value.Scopes {
			current.scopes[scope] = struct{}{}
		}

		grants[value.ClientID] = current
	}

	if err := cursor.Err(); err != nil {
		return nil, mapError(err)
	}

	result := make([]mcpauth.AuthorizedClient, 0, len(grants))
	for clientID, grant := range grants {
		client, err := r.GetClient(ctx, clientID)
		if err != nil {
			return nil, err
		}

		scopes := make([]string, 0, len(grant.scopes))
		for scope := range grant.scopes {
			scopes = append(scopes, scope)
		}

		slices.Sort(scopes)
		result = append(result, mcpauth.AuthorizedClient{
			ID: client.ID, Name: client.Name, Scopes: scopes,
		})
	}

	slices.SortFunc(result, func(left, right mcpauth.AuthorizedClient) int {
		return strings.Compare(left.Name, right.Name)
	})

	return result, nil
}

func (r *OAuthRepository) RevokeClient(
	ctx context.Context,
	subject, clientID string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	revokeGeneration, err := r.IncrementGrantGeneration(ctx, subject, clientID)
	if err != nil {
		return err
	}

	return r.archiveClientGrantTokensBeforeGeneration(ctx, subject, clientID, revokeGeneration, now)
}

func (r *OAuthRepository) archiveClientGrantTokensBeforeGeneration(
	ctx context.Context,
	subject, clientID string,
	revokeGeneration uint64,
	now time.Time,
) error {
	cursor, err := r.collection.Find(ctx, bson.M{
		"kind":    bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}},
		"subject": subject, "client_id": clientID, "archived_at": nil,
		"$or": bson.A{
			bson.M{"grant_generation": bson.M{"$lt": revokeGeneration}},
			bson.M{"grant_generation": bson.M{"$exists": false}},
		},
	})
	if err != nil {
		return mapError(err)
	}

	families := make(map[string]struct{})

	for cursor.Next(ctx) {
		var token oauthTokenDTO
		if err := cursor.Decode(&token); err != nil {
			_ = cursor.Close(ctx)

			return mapError(err)
		}

		families[token.FamilyID] = struct{}{}
	}

	if err := cursor.Err(); err != nil {
		_ = cursor.Close(ctx)

		return mapError(err)
	}

	_ = cursor.Close(ctx)
	for familyID := range families {
		if err := r.markFamilyRevoked(ctx, familyID, subject, clientID, now); err != nil {
			return err
		}
	}

	_, err = r.collection.UpdateMany(ctx, bson.M{
		"kind":    bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}},
		"subject": subject, "client_id": clientID, "archived_at": nil,
		"$or": bson.A{
			bson.M{"grant_generation": bson.M{"$lt": revokeGeneration}},
			bson.M{"grant_generation": bson.M{"$exists": false}},
		},
	}, bson.M{"$set": bson.M{"archived_at": now.UTC()}})

	return mapError(err)
}

func (r *OAuthRepository) CurrentGrantGeneration(
	ctx context.Context,
	subject, clientID string,
) (uint64, error) {
	var value oauthGrantGenerationDTO

	err := r.collection.FindOne(ctx, bson.M{
		"kind": oauthKindGrantGeneration, "subject": subject, "client_id": clientID,
	}).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}

	if err != nil {
		return 0, mapError(err)
	}

	return value.Generation, nil
}

func (r *OAuthRepository) IncrementGrantGeneration(
	ctx context.Context,
	subject, clientID string,
) (uint64, error) {
	var value oauthGrantGenerationDTO

	err := r.collection.FindOneAndUpdate(
		ctx,
		bson.M{"kind": oauthKindGrantGeneration, "subject": subject, "client_id": clientID},
		bson.M{"$inc": bson.M{"generation": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&value)
	if err != nil {
		return 0, mapError(err)
	}

	return value.Generation, nil
}

func (r *OAuthRepository) familyRevoked(ctx context.Context, familyID string) (bool, error) {
	if familyID == "" {
		return false, nil
	}

	err := r.collection.FindOne(ctx, bson.M{
		"kind": oauthKindRevokedFamily, "family_id": familyID,
	}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}

	if err != nil {
		return false, mapError(err)
	}

	return true, nil
}

func (r *OAuthRepository) markFamilyRevoked(
	ctx context.Context,
	familyID, subject, clientID string,
	now time.Time,
) error {
	_, err := r.collection.UpdateOne(
		ctx,
		bson.M{"kind": oauthKindRevokedFamily, "family_id": familyID},
		bson.M{"$setOnInsert": bson.M{
			"kind": oauthKindRevokedFamily, "family_id": familyID,
			"subject": subject, "client_id": clientID, "revoked_at": now.UTC(),
		}},
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}

func toCode(v mcpauth.Code) oauthCodeDTO {
	return oauthCodeDTO{
		Kind:            oauthKindCode,
		Hash:            v.Hash,
		ClientID:        v.ClientID,
		RedirectURI:     v.RedirectURI,
		Challenge:       v.Challenge,
		Resource:        v.Resource,
		Subject:         v.Subject,
		Scopes:          v.Scopes,
		GrantGeneration: v.GrantGeneration,
		ExpiresAt:       v.ExpiresAt.UTC(),
		CreatedAt:       v.CreatedAt.UTC(),
		ArchivedAt:      v.ArchivedAt,
	}
}

func fromCode(d oauthCodeDTO) mcpauth.Code {
	return mcpauth.Code{
		Hash:            d.Hash,
		ClientID:        d.ClientID,
		RedirectURI:     d.RedirectURI,
		Challenge:       d.Challenge,
		Resource:        d.Resource,
		Subject:         d.Subject,
		Scopes:          d.Scopes,
		GrantGeneration: d.GrantGeneration,
		ExpiresAt:       d.ExpiresAt.UTC(),
		CreatedAt:       d.CreatedAt.UTC(),
		ArchivedAt:      d.ArchivedAt,
	}
}

func toToken(v mcpauth.Token) oauthTokenDTO {
	return oauthTokenDTO{
		Hash:            v.Hash,
		ClientID:        v.ClientID,
		Subject:         v.Subject,
		Resource:        v.Resource,
		FamilyID:        v.FamilyID,
		Kind:            v.Kind,
		Scopes:          v.Scopes,
		GrantGeneration: v.GrantGeneration,
		ExpiresAt:       v.ExpiresAt.UTC(),
		CreatedAt:       v.CreatedAt.UTC(),
		ArchivedAt:      v.ArchivedAt,
	}
}

func fromToken(d oauthTokenDTO) mcpauth.Token {
	return mcpauth.Token{
		Hash:            d.Hash,
		ClientID:        d.ClientID,
		Subject:         d.Subject,
		Resource:        d.Resource,
		FamilyID:        d.FamilyID,
		Kind:            d.Kind,
		Scopes:          d.Scopes,
		GrantGeneration: d.GrantGeneration,
		ExpiresAt:       d.ExpiresAt.UTC(),
		CreatedAt:       d.CreatedAt.UTC(),
		ArchivedAt:      d.ArchivedAt,
	}
}

func has(v []string, w string) bool {
	return slices.Contains(v, w)
}
