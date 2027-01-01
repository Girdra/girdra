package mongo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	oidcProviderCodeKind    = "oidc_code"
	oidcProviderSessionKind = "oidc_session"
	oidcProviderRefreshKind = "oidc_refresh"
)

type OIDCProviderRepository struct {
	collection  *mongo.Collection
	revocations *mongo.Collection
	database    *Database
}

const (
	oidcRevocationCounterIDPrefix = "sequence:"
	oidcRevocationCounterKind     = "counter"
	oidcRevocationEventKind       = "event"
)

type oidcRevocationDTO struct {
	ID             string     `bson:"_id"`
	Kind           string     `bson:"kind"`
	EventID        string     `bson:"event_id"`
	ClientKey      string     `bson:"client_key"`
	Subject        string     `bson:"subject"`
	GrantID        string     `bson:"grant_id"`
	EventKind      string     `bson:"event_kind"`
	Sequence       int64      `bson:"sequence"`
	IssuedAt       time.Time  `bson:"issued_at"`
	AcknowledgedAt *time.Time `bson:"acknowledged_at,omitempty"`
	IdempotencyKey string     `bson:"idempotency_key"`
}

type oidcRevocationCounterDTO struct {
	ID       string `bson:"_id"`
	Kind     string `bson:"kind"`
	Sequence int64  `bson:"sequence"`
}

type oidcAuthorizationCodeDTO struct {
	Kind        string     `bson:"kind"`
	Hash        string     `bson:"hash"`
	ClientKey   string     `bson:"client_key"`
	RedirectURI string     `bson:"redirect_uri"`
	Challenge   string     `bson:"challenge"`
	Nonce       string     `bson:"nonce"`
	Subject     string     `bson:"subject"`
	Email       string     `bson:"email"`
	Name        string     `bson:"name,omitempty"`
	Device      string     `bson:"device"`
	Apps        []string   `bson:"apps"`
	Scopes      []string   `bson:"scopes"`
	CreatedAt   time.Time  `bson:"created_at"`
	ExpiresAt   time.Time  `bson:"expires_at"`
	ConsumedAt  *time.Time `bson:"consumed_at,omitempty"`
}

type oidcSessionDTO struct {
	ID         string     `bson:"_id"`
	Kind       string     `bson:"kind"`
	ClientKey  string     `bson:"client_key"`
	Subject    string     `bson:"subject"`
	Email      string     `bson:"email"`
	Name       string     `bson:"name,omitempty"`
	Device     string     `bson:"device"`
	Apps       []string   `bson:"apps"`
	Scopes     []string   `bson:"scopes"`
	CreatedAt  time.Time  `bson:"created_at"`
	ExpiresAt  time.Time  `bson:"expires_at"`
	LastUsedAt time.Time  `bson:"last_used_at"`
	RevokedAt  *time.Time `bson:"revoked_at,omitempty"`
}

type oidcRefreshTokenDTO struct {
	Hash       string     `bson:"_id"`
	Kind       string     `bson:"kind"`
	SessionID  string     `bson:"session_id"`
	ClientKey  string     `bson:"client_key"`
	Email      string     `bson:"email"`
	CreatedAt  time.Time  `bson:"created_at"`
	ExpiresAt  time.Time  `bson:"expires_at"`
	ConsumedAt *time.Time `bson:"consumed_at,omitempty"`
	RevokedAt  *time.Time `bson:"revoked_at,omitempty"`
}

func NewOIDCProviderRepository(db *Database) *OIDCProviderRepository {
	return &OIDCProviderRepository{
		collection:  db.DB.Collection(oauthCollection),
		revocations: db.DB.Collection("oidc_revocations"),
		database:    db,
	}
}

func (r *OIDCProviderRepository) AppendRevocation(
	ctx context.Context,
	value oidcprovider.Revocation,
) (oidcprovider.Revocation, error) {
	if value.IdempotencyKey == "" {
		return oidcprovider.Revocation{}, oidcprovider.ErrInvalidRevocation
	}

	err := r.database.withTransaction(ctx, func(transactionCtx context.Context) error {
		var existing oidcRevocationDTO

		findErr := r.revocations.FindOne(transactionCtx, bson.M{
			"kind": oidcRevocationEventKind, "idempotency_key": value.IdempotencyKey,
		}).Decode(&existing)
		if findErr == nil {
			value = fromOIDCRevocationDTO(existing)

			return nil
		}

		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return findErr
		}

		var sequence oidcRevocationCounterDTO

		counterErr := r.revocations.FindOneAndUpdate(
			transactionCtx,
			bson.M{
				"_id":  revocationSequenceID(value.ClientKey, value.Subject),
				"kind": oidcRevocationCounterKind,
			},
			bson.M{"$inc": bson.M{"sequence": int64(1)}},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&sequence)
		if counterErr != nil {
			return counterErr
		}

		value.Sequence = sequence.Sequence
		value.Version = sequence.Sequence
		value.IssuedAt = value.IssuedAt.UTC()
		_, insertErr := r.revocations.InsertOne(transactionCtx, toOIDCRevocationDTO(value))

		return insertErr
	})
	if err != nil {
		if mongo.IsDuplicateKeyError(err) || errors.Is(err, domain.ErrConflict) {
			var existing oidcRevocationDTO

			findErr := r.revocations.FindOne(ctx, bson.M{
				"kind": oidcRevocationEventKind, "idempotency_key": value.IdempotencyKey,
			}).Decode(&existing)
			if findErr == nil {
				return fromOIDCRevocationDTO(existing), nil
			}
		}

		return oidcprovider.Revocation{}, mapError(err)
	}

	return value, nil
}

func toOIDCRevocationDTO(value oidcprovider.Revocation) oidcRevocationDTO {
	return oidcRevocationDTO{
		ID: value.EventID, Kind: oidcRevocationEventKind, EventID: value.EventID,
		ClientKey: value.ClientKey, Subject: value.Subject, GrantID: value.GrantID,
		EventKind: value.Kind, Sequence: value.Sequence, IssuedAt: value.IssuedAt.UTC(),
		AcknowledgedAt: value.AcknowledgedAt, IdempotencyKey: value.IdempotencyKey,
	}
}

func fromOIDCRevocationDTO(value oidcRevocationDTO) oidcprovider.Revocation {
	return oidcprovider.Revocation{
		EventID: value.EventID, ClientKey: value.ClientKey, Subject: value.Subject,
		GrantID: value.GrantID, Kind: value.EventKind, Sequence: value.Sequence,
		Version:  value.Sequence,
		IssuedAt: value.IssuedAt.UTC(), AcknowledgedAt: value.AcknowledgedAt,
		IdempotencyKey: value.IdempotencyKey,
	}
}

func (r *OIDCProviderRepository) ListRevocations(
	ctx context.Context,
	clientKey, subject string,
	cursor int64,
	limit int,
) ([]oidcprovider.Revocation, int64, error) {
	findOptions := options.Find().SetSort(bson.D{{Key: "sequence", Value: 1}}).SetLimit(int64(limit))

	rows, err := r.revocations.Find(ctx, bson.M{
		"kind": oidcRevocationEventKind, "client_key": clientKey,
		"subject": subject, "sequence": bson.M{"$gt": cursor},
	}, findOptions)
	if err != nil {
		return nil, cursor, err
	}

	defer func() { _ = rows.Close(ctx) }()

	var values []oidcRevocationDTO
	if err = rows.All(ctx, &values); err != nil {
		return nil, cursor, err
	}

	result := make([]oidcprovider.Revocation, 0, len(values))
	next := cursor

	for _, value := range values {
		result = append(result, oidcprovider.Revocation{
			EventID: value.EventID, ClientKey: value.ClientKey, Subject: value.Subject,
			GrantID: value.GrantID, Kind: value.EventKind, Sequence: value.Sequence,
			Version: value.Sequence, IssuedAt: value.IssuedAt.UTC(),
			AcknowledgedAt: value.AcknowledgedAt,
		})
		next = value.Sequence
	}

	if len(values) < limit {
		var counter oidcRevocationCounterDTO
		if err = r.revocations.FindOne(ctx, bson.M{
			"_id": revocationSequenceID(clientKey, subject), "kind": oidcRevocationCounterKind,
		}).Decode(&counter); err == nil && counter.Sequence > next {
			next = counter.Sequence
		} else if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return nil, cursor, err
		}
	}

	return result, next, nil
}

func revocationSequenceID(clientKey, subject string) string {
	sum := sha256.Sum256([]byte(clientKey + "\x00" + subject))

	return oidcRevocationCounterIDPrefix + hex.EncodeToString(sum[:])
}

func (r *OIDCProviderRepository) AcknowledgeRevocation(
	ctx context.Context,
	clientKey, subject, eventID string,
	at time.Time,
) error {
	result, err := r.revocations.UpdateOne(ctx, bson.M{
		"_id": eventID, "kind": oidcRevocationEventKind,
		"client_key": clientKey, "subject": subject,
		"$or": bson.A{bson.M{"acknowledged_at": nil}, bson.M{"acknowledged_at": bson.M{"$exists": false}}},
	}, bson.M{"$set": bson.M{"acknowledged_at": at.UTC()}})
	if err != nil {
		return err
	}

	if result.MatchedCount > 0 {
		return nil
	}

	// A repeated acknowledgement is success, but an event owned by another
	// client or subject is deliberately indistinguishable from a missing one.
	var existing oidcRevocationDTO

	err = r.revocations.FindOne(ctx, bson.M{
		"_id": eventID, "kind": oidcRevocationEventKind,
		"client_key": clientKey, "subject": subject,
	}).Decode(&existing)
	if err != nil {
		return mapError(err)
	}

	return nil
}

func toOIDCCodeDTO(value oidcprovider.AuthorizationCode) oidcAuthorizationCodeDTO {
	return oidcAuthorizationCodeDTO{
		Kind: oidcProviderCodeKind, Hash: value.Hash, ClientKey: value.ClientKey,
		RedirectURI: value.RedirectURI, Challenge: value.Challenge, Nonce: value.Nonce,
		Subject: value.Subject, Email: value.Email, Name: value.Name, Device: value.Device,
		Apps: append([]string{}, value.Apps...), Scopes: append([]string{}, value.Scopes...),
		CreatedAt: value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
	}
}

func fromOIDCCodeDTO(value oidcAuthorizationCodeDTO) oidcprovider.AuthorizationCode {
	return oidcprovider.AuthorizationCode{
		Hash: value.Hash, ClientKey: value.ClientKey, RedirectURI: value.RedirectURI,
		Challenge: value.Challenge, Nonce: value.Nonce, Subject: value.Subject,
		Email: value.Email, Name: value.Name, Device: value.Device,
		Apps:   append([]string{}, value.Apps...),
		Scopes: append([]string{}, value.Scopes...), CreatedAt: value.CreatedAt.UTC(),
		ExpiresAt: value.ExpiresAt.UTC(),
	}
}

func toOIDCSessionDTO(value oidcprovider.Session) oidcSessionDTO {
	return oidcSessionDTO{
		ID: value.ID, Kind: oidcProviderSessionKind, ClientKey: value.ClientKey,
		Subject: value.Subject, Email: value.Email, Name: value.Name, Device: value.Device,
		Apps: append([]string{}, value.Apps...), Scopes: append([]string{}, value.Scopes...),
		CreatedAt: value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
		LastUsedAt: value.LastUsedAt.UTC(), RevokedAt: value.RevokedAt,
	}
}

func fromOIDCSessionDTO(value oidcSessionDTO) oidcprovider.Session {
	return oidcprovider.Session{
		ID: value.ID, ClientKey: value.ClientKey, Subject: value.Subject,
		Email: value.Email, Name: value.Name, Device: value.Device,
		Apps:      append([]string{}, value.Apps...),
		Scopes:    append([]string{}, value.Scopes...),
		CreatedAt: value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
		LastUsedAt: value.LastUsedAt.UTC(), RevokedAt: value.RevokedAt,
	}
}

func (r *OIDCProviderRepository) CreateCode(ctx context.Context, value oidcprovider.AuthorizationCode) error {
	_, err := r.collection.InsertOne(ctx, toOIDCCodeDTO(value))

	return mapError(err)
}

func (r *OIDCProviderRepository) ConsumeCode(
	ctx context.Context,
	hash string,
	now time.Time,
) (oidcprovider.AuthorizationCode, error) {
	var value oidcAuthorizationCodeDTO

	err := r.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"kind": oidcProviderCodeKind, "hash": hash, "consumed_at": nil,
			"expires_at": bson.M{"$gt": now.UTC()},
		},
		bson.M{"$set": bson.M{"consumed_at": now.UTC()}},
	).Decode(&value)
	if err != nil {
		return oidcprovider.AuthorizationCode{}, oidcprovider.ErrInvalidGrant
	}

	return fromOIDCCodeDTO(value), nil
}

func (r *OIDCProviderRepository) CreateSession(
	ctx context.Context,
	value oidcprovider.Session,
	refreshHash string,
) error {
	_, err := r.collection.InsertOne(ctx, toOIDCSessionDTO(value))
	if err != nil {
		return mapError(err)
	}

	if refreshHash == "" {
		return nil
	}

	_, err = r.collection.InsertOne(ctx, oidcRefreshTokenDTO{
		Hash: refreshHash, Kind: oidcProviderRefreshKind, SessionID: value.ID,
		ClientKey: value.ClientKey, Email: value.Email, CreatedAt: value.CreatedAt.UTC(),
		ExpiresAt: value.ExpiresAt.UTC(),
	})
	if err != nil {
		_ = r.RevokeSession(ctx, value.ID, time.Now().UTC())

		return mapError(err)
	}

	return nil
}

func (r *OIDCProviderRepository) GetSession(
	ctx context.Context,
	id string,
) (oidcprovider.Session, error) {
	var value oidcSessionDTO

	err := r.collection.FindOne(
		ctx,
		bson.M{"_id": id, "kind": oidcProviderSessionKind},
	).Decode(&value)
	if err != nil {
		return oidcprovider.Session{}, mapError(err)
	}

	return fromOIDCSessionDTO(value), nil
}

func (r *OIDCProviderRepository) FindRefresh(
	ctx context.Context,
	hash string,
) (oidcprovider.Session, error) {
	var refresh oidcRefreshTokenDTO

	err := r.collection.FindOne(ctx, bson.M{
		"_id": hash, "kind": oidcProviderRefreshKind,
	}).Decode(&refresh)
	if err != nil {
		return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
	}

	return r.GetSession(ctx, refresh.SessionID)
}

func (r *OIDCProviderRepository) RotateRefresh(
	ctx context.Context,
	oldHash, nextHash string,
	now time.Time,
) (oidcprovider.Session, error) {
	var refresh oidcRefreshTokenDTO

	err := r.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"_id": oldHash, "kind": oidcProviderRefreshKind,
			"consumed_at": nil,
			"revoked_at":  nil, "expires_at": bson.M{"$gt": now.UTC()},
		},
		bson.M{"$set": bson.M{"consumed_at": now.UTC()}},
	).Decode(&refresh)
	if err == nil {
		session, getErr := r.GetSession(ctx, refresh.SessionID)
		if getErr != nil || session.RevokedAt != nil || !session.ExpiresAt.After(now.UTC()) {
			return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
		}

		_, insertErr := r.collection.InsertOne(ctx, oidcRefreshTokenDTO{
			Hash: nextHash, Kind: oidcProviderRefreshKind, SessionID: session.ID,
			ClientKey: session.ClientKey, Email: session.Email,
			CreatedAt: now.UTC(), ExpiresAt: session.ExpiresAt.UTC(),
		})
		if insertErr != nil {
			_ = r.RevokeSession(ctx, session.ID, now.UTC())

			return oidcprovider.Session{}, mapError(insertErr)
		}

		var updated oidcSessionDTO

		updateErr := r.collection.FindOneAndUpdate(ctx, bson.M{
			"_id": session.ID, "kind": oidcProviderSessionKind,
			"revoked_at": nil, "expires_at": bson.M{"$gt": now.UTC()},
		}, bson.M{"$set": bson.M{"last_used_at": now.UTC()}}).Decode(&updated)
		if updateErr != nil {
			_ = r.RevokeSession(ctx, session.ID, now.UTC())

			return oidcprovider.Session{}, oidcprovider.ErrRefreshReuse
		}

		return fromOIDCSessionDTO(updated), nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return oidcprovider.Session{}, err
	}

	findErr := r.collection.FindOne(ctx, bson.M{
		"_id": oldHash, "kind": oidcProviderRefreshKind,
	}).Decode(&refresh)
	if findErr == nil && refresh.ConsumedAt != nil {
		_ = r.RevokeSession(ctx, refresh.SessionID, now.UTC())

		return oidcprovider.Session{}, oidcprovider.ErrRefreshReuse
	}

	return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
}

func (r *OIDCProviderRepository) RevokeSession(ctx context.Context, id string, now time.Time) error {
	_, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": id, "kind": oidcProviderSessionKind, "revoked_at": nil},
		bson.M{"$set": bson.M{"revoked_at": now.UTC()}},
	)
	if err != nil {
		return err
	}

	_, err = r.collection.UpdateMany(ctx, bson.M{
		"kind": oidcProviderRefreshKind, "session_id": id, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"revoked_at": now.UTC()}})

	return err
}

func (r *OIDCProviderRepository) RevokeClient(ctx context.Context, clientKey string, now time.Time) error {
	_, err := r.collection.UpdateMany(ctx, bson.M{
		"kind": oidcProviderSessionKind, "client_key": clientKey, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"revoked_at": now.UTC()}})
	if err != nil {
		return err
	}

	_, err = r.collection.UpdateMany(ctx, bson.M{
		"kind": oidcProviderRefreshKind, "client_key": clientKey, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"revoked_at": now.UTC()}})

	return err
}

func (r *OIDCProviderRepository) RevokeMemberApplication(
	ctx context.Context,
	email, clientKey string,
	now time.Time,
) error {
	_, err := r.collection.UpdateMany(ctx, bson.M{
		"kind": oidcProviderSessionKind, "email": email,
		"client_key": clientKey, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"revoked_at": now.UTC()}})
	if err != nil {
		return err
	}

	_, err = r.collection.UpdateMany(ctx, bson.M{
		"kind": oidcProviderRefreshKind, "email": email,
		"client_key": clientKey, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"revoked_at": now.UTC()}})

	return err
}

func (r *OIDCProviderRepository) RevokeApplication(
	ctx context.Context,
	email, clientKey string,
	now time.Time,
) error {
	return r.RevokeMemberApplication(ctx, email, clientKey, now)
}

func (r *OIDCProviderRepository) ListSessions(
	ctx context.Context,
	email string,
	now time.Time,
) ([]oidcprovider.Session, error) {
	cursor, err := r.collection.Find(ctx, bson.M{
		"kind": oidcProviderSessionKind, "email": email,
		"revoked_at": nil, "expires_at": bson.M{"$gt": now.UTC()},
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = cursor.Close(ctx) }()

	var values []oidcSessionDTO
	if err = cursor.All(ctx, &values); err != nil {
		return nil, err
	}

	result := make([]oidcprovider.Session, 0, len(values))
	for _, value := range values {
		result = append(result, fromOIDCSessionDTO(value))
	}

	return result, nil
}

func (r *OIDCProviderRepository) TouchSession(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{
		"_id": id, "kind": oidcProviderSessionKind, "revoked_at": nil,
	}, bson.M{"$set": bson.M{"last_used_at": now.UTC()}})

	return err
}
