package mongo

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/auth"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	authenticatorRecordsCollection    = "passkey_credentials"
	authenticatorCeremoniesCollection = "passkey_ceremonies"
)

type passkeyCredentialDTO struct {
	ID             []byte     `bson:"credential_id"`
	UserEmail      string     `bson:"user_email"`
	UserID         []byte     `bson:"user_id"`
	PublicKey      []byte     `bson:"public_key"`
	Counter        uint32     `bson:"counter"`
	UserPresent    bool       `bson:"user_present"`
	UserVerified   bool       `bson:"user_verified"`
	BackupEligible bool       `bson:"backup_eligible"`
	BackupState    bool       `bson:"backup_state"`
	Transports     []string   `bson:"transports"`
	DisplayName    string     `bson:"display_name"`
	CreatedAt      time.Time  `bson:"created_at"`
	LastUsedAt     *time.Time `bson:"last_used_at,omitempty"`
}

type passkeyCeremonyDTO struct {
	ID        string    `bson:"_id"`
	UserEmail string    `bson:"user_email"`
	ReturnTo  string    `bson:"return_to,omitempty"`
	Purpose   string    `bson:"purpose"`
	Session   []byte    `bson:"session"`
	ExpiresAt time.Time `bson:"expires_at"`
}

type PasskeyRepository struct {
	credentials *mongo.Collection
	ceremonies  *mongo.Collection
}

func NewPasskeyRepository(db *Database) *PasskeyRepository {
	return &PasskeyRepository{
		credentials: db.DB.Collection(authenticatorRecordsCollection),
		ceremonies:  db.DB.Collection(authenticatorCeremoniesCollection),
	}
}

func (r *PasskeyRepository) ListPasskeys(
	ctx context.Context,
	email string,
) ([]auth.PasskeyCredential, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.credentials.Find(ctx, bson.M{"user_email": email},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	values := make([]auth.PasskeyCredential, 0)

	for cursor.Next(ctx) {
		var value passkeyCredentialDTO
		if err := cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		values = append(values, fromPasskeyDTO(value))
	}

	return values, mapError(cursor.Err())
}

func (r *PasskeyRepository) FindPasskey(
	ctx context.Context,
	id []byte,
) (auth.PasskeyCredential, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value passkeyCredentialDTO

	err := r.credentials.FindOne(ctx, bson.M{"credential_id": id}).Decode(&value)

	return fromPasskeyDTO(value), mapError(err)
}

func (r *PasskeyRepository) CreatePasskey(
	ctx context.Context,
	value auth.PasskeyCredential,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.credentials.InsertOne(ctx, toPasskeyDTO(value))
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrConflict
	}

	return mapError(err)
}

func (r *PasskeyRepository) RenamePasskey(
	ctx context.Context,
	email, id, name string,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	credentialID, err := decodePasskeyID(id)
	if err != nil {
		return domain.ErrNotFound
	}

	result, err := r.credentials.UpdateOne(ctx,
		bson.M{"user_email": email, "credential_id": credentialID},
		bson.M{"$set": bson.M{"display_name": name}})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrNotFound
	}

	return nil
}

func (r *PasskeyRepository) DeletePasskey(
	ctx context.Context,
	email, id string,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	credentialID, err := decodePasskeyID(id)
	if err != nil {
		return domain.ErrNotFound
	}
	// Google remains the account recovery method, so removing the final passkey
	// does not remove the account's final sign-in method.
	result, err := r.credentials.DeleteOne(ctx,
		bson.M{"user_email": email, "credential_id": credentialID})
	if err != nil {
		return mapError(err)
	}

	if result.DeletedCount == 0 {
		return domain.ErrNotFound
	}

	return nil
}

func (r *PasskeyRepository) DeleteMemberPasskeys(
	ctx context.Context,
	email string,
) (int64, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.credentials.DeleteMany(ctx, bson.M{"user_email": email})
	if err != nil {
		return 0, mapError(err)
	}

	return result.DeletedCount, nil
}

func (r *PasskeyRepository) StorePasskeyCeremony(
	ctx context.Context,
	value auth.PasskeyCeremony,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.ceremonies.InsertOne(ctx, passkeyCeremonyDTO{
		ID: value.ID, UserEmail: value.UserEmail, ReturnTo: value.ReturnTo, Purpose: value.Purpose,
		Session: value.Session, ExpiresAt: value.ExpiresAt.UTC(),
	})

	return mapError(err)
}

func (r *PasskeyRepository) ConsumePasskeyCeremony(
	ctx context.Context,
	id, email, purpose string,
	now time.Time,
) (auth.PasskeyCeremony, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value passkeyCeremonyDTO

	filter := bson.M{
		"_id": id, "purpose": purpose, "expires_at": bson.M{"$gt": now.UTC()},
	}
	if email != "" {
		filter["user_email"] = email
	}

	err := r.ceremonies.FindOneAndDelete(ctx, filter).Decode(&value)
	if err != nil {
		return auth.PasskeyCeremony{}, mapError(err)
	}

	return auth.PasskeyCeremony{
		ID: value.ID, UserEmail: value.UserEmail, ReturnTo: value.ReturnTo, Purpose: value.Purpose,
		Session: value.Session, ExpiresAt: value.ExpiresAt.UTC(),
	}, nil
}

func (r *PasskeyRepository) UpdatePasskeyCounter(
	ctx context.Context,
	email string,
	id []byte,
	previous, next uint32,
	flags webauthn.CredentialFlags,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.credentials.UpdateOne(ctx,
		bson.M{"user_email": email, "credential_id": id, "counter": previous},
		bson.M{"$set": bson.M{
			"counter": next, "user_present": flags.UserPresent,
			"user_verified": flags.UserVerified, "backup_eligible": flags.BackupEligible,
			"backup_state": flags.BackupState, "last_used_at": now.UTC(),
		}})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func toPasskeyDTO(value auth.PasskeyCredential) passkeyCredentialDTO {
	return passkeyCredentialDTO{
		ID: value.ID, UserEmail: value.UserEmail, UserID: value.UserID,
		PublicKey: value.PublicKey, Counter: value.Counter,
		UserPresent: value.UserPresent, UserVerified: value.UserVerified,
		BackupEligible: value.BackupEligible, BackupState: value.BackupState,
		Transports: value.Transports, DisplayName: value.DisplayName,
		CreatedAt: value.CreatedAt.UTC(), LastUsedAt: value.LastUsedAt,
	}
}

func fromPasskeyDTO(value passkeyCredentialDTO) auth.PasskeyCredential {
	return auth.PasskeyCredential{
		ID: value.ID, UserEmail: value.UserEmail, UserID: value.UserID,
		PublicKey: value.PublicKey, Counter: value.Counter,
		UserPresent: value.UserPresent, UserVerified: value.UserVerified,
		BackupEligible: value.BackupEligible, BackupState: value.BackupState,
		Transports: value.Transports, DisplayName: value.DisplayName,
		CreatedAt: value.CreatedAt.UTC(), LastUsedAt: value.LastUsedAt,
	}
}

func decodePasskeyID(value string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) == 0 {
		return nil, errors.New("invalid passkey id")
	}

	return decoded, nil
}
