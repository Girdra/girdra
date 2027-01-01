package mongo

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
)

// auth_revocations stores family tombstones and monotonic user generations so
// concurrent token creation cannot bypass logout/revoke-all or depend on clock
// synchronization between API instances.
const authRevocationCollection = "auth_revocations"

type RefreshTokenRepository struct {
	collection  *mongo.Collection
	revocations *mongo.Collection
}

func NewRefreshTokenRepository(db *Database) *RefreshTokenRepository {
	return &RefreshTokenRepository{
		collection:  db.DB.Collection(oauthCollection),
		revocations: db.DB.Collection(authRevocationCollection),
	}
}

func (r *RefreshTokenRepository) Create(
	ctx context.Context,
	value auth.RefreshTokenRecord,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	authGeneration := uint64(0)
	if value.AuthGeneration != nil {
		authGeneration = *value.AuthGeneration
	} else {
		var err error

		authGeneration, err = r.userGeneration(ctx, value.UserEmail)
		if err != nil {
			return err
		}
	}

	_, err := r.collection.InsertOne(
		ctx,
		refreshTokenDTO{
			Kind:             oauthKindAuthRefresh,
			ID:               value.ID,
			FamilyID:         value.FamilyID,
			UserEmail:        value.UserEmail,
			UserName:         value.UserName,
			UserPicture:      value.UserPicture,
			TokenHash:        value.TokenHash,
			IssuedAt:         value.IssuedAt.UTC(),
			LastUsedAt:       value.LastUsedAt.UTC(),
			ExpiresAt:        value.ExpiresAt.UTC(),
			AuthGeneration:   authGeneration,
			RevokedAt:        value.RevokedAt,
			ReplacedBy:       value.ReplacedBy,
			Device:           value.Device,
			ApproxIP:         value.ApproxIP,
			DeviceKey:        value.DeviceKey,
			SessionStartedAt: value.SessionStartedAt.UTC(),
			AuthenticatedAt:  value.AuthenticatedAt.UTC(),
		},
	)

	return mapError(err)
}

func (r *RefreshTokenRepository) FindByHash(
	ctx context.Context,
	hash string,
) (auth.RefreshTokenRecord, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value refreshTokenDTO
	if err := r.collection.FindOne(ctx, bson.M{"kind": oauthKindAuthRefresh, "token_hash": hash}).
		Decode(&value); err != nil {
		return auth.RefreshTokenRecord{}, mapError(err)
	}

	record := auth.RefreshTokenRecord{
		ID:               value.ID,
		FamilyID:         value.FamilyID,
		UserEmail:        value.UserEmail,
		UserName:         value.UserName,
		UserPicture:      value.UserPicture,
		TokenHash:        value.TokenHash,
		IssuedAt:         value.IssuedAt.UTC(),
		LastUsedAt:       value.LastUsedAt.UTC(),
		ExpiresAt:        value.ExpiresAt.UTC(),
		AuthGeneration:   &value.AuthGeneration,
		RevokedAt:        value.RevokedAt,
		ReplacedBy:       value.ReplacedBy,
		Device:           value.Device,
		ApproxIP:         value.ApproxIP,
		DeviceKey:        value.DeviceKey,
		SessionStartedAt: value.SessionStartedAt.UTC(),
		AuthenticatedAt:  value.AuthenticatedAt.UTC(),
	}

	// These marker lookups cover the gap where a refresh inserts its successor
	// after a revocation's UpdateMany has already completed.
	if revokedAt, err := r.revocationTime(ctx, "family:"+record.FamilyID); err != nil {
		return auth.RefreshTokenRecord{}, err
	} else if revokedAt != nil && record.RevokedAt == nil {
		record.RevokedAt = revokedAt
	}

	if marker, err := r.revocationMarker(ctx, "user:"+record.UserEmail); err != nil {
		return auth.RefreshTokenRecord{}, err
	} else if record.AuthGeneration != nil &&
		*record.AuthGeneration < marker.Generation &&
		record.RevokedAt == nil {
		revokedAt := marker.RevokedAt.UTC()
		record.RevokedAt = &revokedAt
	}

	return record, nil
}

func (r *RefreshTokenRepository) ListActiveSessions(
	ctx context.Context,
	email string,
	now time.Time,
) ([]auth.ActiveSession, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"kind":       oauthKindAuthRefresh,
		"user_email": email,
		"revoked_at": nil,
		"expires_at": bson.M{"$gt": now.UTC()},
	}, options.Find().SetSort(bson.D{{Key: "last_used_at", Value: -1}}))
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	sessions := make([]auth.ActiveSession, 0)
	seenFamilies := make(map[string]struct{})

	for cursor.Next(ctx) {
		var value refreshTokenDTO
		if err := cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		record, err := r.FindByHash(ctx, value.TokenHash)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}

		if err != nil {
			return nil, err
		}

		if record.RevokedAt != nil || !now.Before(record.ExpiresAt) {
			continue
		}

		if _, exists := seenFamilies[value.FamilyID]; exists {
			continue
		}

		seenFamilies[value.FamilyID] = struct{}{}

		device := record.Device
		if device == "" {
			device = "Session already open"
		}

		startedAt := record.SessionStartedAt
		if startedAt.IsZero() {
			startedAt = record.IssuedAt
		}

		sessions = append(sessions, auth.ActiveSession{
			FamilyID: record.FamilyID, Device: device, ApproxIP: record.ApproxIP,
			IssuedAt: startedAt.UTC(), LastUsedAt: record.LastUsedAt.UTC(),
		})
	}

	if err := cursor.Err(); err != nil {
		return nil, mapError(err)
	}

	return sessions, nil
}

func (r *RefreshTokenRepository) KnownDevice(
	ctx context.Context,
	email, deviceKey string,
) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	err := r.collection.FindOne(ctx, bson.M{
		"kind": oauthKindAuthRefresh, "user_email": email, "device_key": deviceKey,
	}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}

	if err != nil {
		return false, mapError(err)
	}

	return true, nil
}

func (r *RefreshTokenRepository) RevokeSession(
	ctx context.Context,
	email, familyID string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var record refreshTokenDTO

	err := r.collection.FindOne(ctx, bson.M{
		"kind": oauthKindAuthRefresh, "user_email": email,
		"family_id": familyID, "revoked_at": nil,
	}).Decode(&record)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.ErrNotFound
		}

		return mapError(err)
	}

	return r.RevokeFamily(ctx, record.FamilyID, now)
}

func (r *RefreshTokenRepository) revocationTime(
	ctx context.Context,
	id string,
) (*time.Time, error) {
	marker, err := r.revocationMarker(ctx, id)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if marker.RevokedAt.IsZero() {
		return nil, nil
	}

	revokedAt := marker.RevokedAt.UTC()

	return &revokedAt, nil
}

type authRevocationMarker struct {
	RevokedAt  time.Time `bson:"revoked_at"`
	Generation uint64    `bson:"generation"`
}

func (r *RefreshTokenRepository) revocationMarker(
	ctx context.Context,
	id string,
) (authRevocationMarker, error) {
	var value authRevocationMarker

	err := r.revocations.FindOne(ctx, bson.M{"_id": id}).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return authRevocationMarker{}, nil
	}

	if err != nil {
		return authRevocationMarker{}, mapError(err)
	}

	return value, nil
}

func (r *RefreshTokenRepository) userGeneration(
	ctx context.Context,
	email string,
) (uint64, error) {
	marker, err := r.revocationMarker(ctx, "user:"+email)

	return marker.Generation, err
}

func (r *RefreshTokenRepository) Consume(
	ctx context.Context,
	previous auth.RefreshTokenRecord,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{
			"kind":       oauthKindAuthRefresh,
			"id":         previous.ID,
			"token_hash": previous.TokenHash,
			"revoked_at": nil,
		},
		bson.M{
			"$set": bson.M{"revoked_at": now.UTC(), "last_used_at": now.UTC()},
		},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *RefreshTokenRepository) RevokeFamily(
	ctx context.Context,
	familyID string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := r.markRevocation(ctx, "family:"+familyID, now); err != nil {
		return err
	}

	_, err := r.collection.UpdateMany(
		ctx,
		bson.M{
			"kind":       oauthKindAuthRefresh,
			"family_id":  familyID,
			"revoked_at": nil,
		},
		bson.M{"$set": bson.M{"revoked_at": now.UTC()}},
	)

	return mapError(err)
}

func (r *RefreshTokenRepository) RevokeToken(
	ctx context.Context,
	hash string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.UpdateOne(
		ctx,
		bson.M{
			"kind":       oauthKindAuthRefresh,
			"token_hash": hash,
			"revoked_at": nil,
		},
		bson.M{"$set": bson.M{"revoked_at": now.UTC()}},
	)

	return mapError(err)
}

func (r *RefreshTokenRepository) markRevocation(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	_, err := r.revocations.UpdateOne(
		ctx,
		bson.M{"_id": id},
		bson.M{"$max": bson.M{"revoked_at": now.UTC()}},
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}

func (r *RefreshTokenRepository) RevokeAll(
	ctx context.Context,
	email string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := r.incrementUserGeneration(ctx, email, now); err != nil {
		return err
	}

	_, err := r.collection.UpdateMany(
		ctx,
		bson.M{
			"kind":       oauthKindAuthRefresh,
			"user_email": email,
			"revoked_at": nil,
		},
		bson.M{"$set": bson.M{"revoked_at": now.UTC()}},
	)

	return mapError(err)
}

func (r *RefreshTokenRepository) incrementUserGeneration(
	ctx context.Context,
	email string,
	now time.Time,
) error {
	_, err := r.revocations.UpdateOne(
		ctx,
		bson.M{"_id": "user:" + email},
		bson.M{
			"$inc": bson.M{"generation": 1},
			"$max": bson.M{"revoked_at": now.UTC()},
		},
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}
