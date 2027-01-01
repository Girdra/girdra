package mongo

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	oidcSigningStateID   = "oidc_signing_state"
	oidcSigningKeyKind   = "oidc_signing_key"
	oidcSigningStateKind = "oidc_signing_state"
)

type OIDCSigningKeyStore struct {
	collection *mongo.Collection
	runtime    *settings.Controller
}

type oidcSigningStateDTO struct {
	ID            string    `bson:"_id"`
	Kind          string    `bson:"kind"`
	CurrentID     string    `bson:"current_id"`
	PreviousID    string    `bson:"previous_id,omitempty"`
	PreviousUntil time.Time `bson:"previous_until,omitempty"`
	RotateAt      time.Time `bson:"rotate_at"`
}

type oidcSigningKeyDTO struct {
	Kind      string    `bson:"kind"`
	ID        string    `bson:"id"`
	Encrypted string    `bson:"encrypted_private_key"`
	CreatedAt time.Time `bson:"created_at"`
}

func NewOIDCSigningKeyStore(db *Database, runtime *settings.Controller) *OIDCSigningKeyStore {
	return &OIDCSigningKeyStore{
		collection: db.DB.Collection(oauthCollection),
		runtime:    runtime,
	}
}

func (s *OIDCSigningKeyStore) secretBox() *connector.SecretBox {
	return connector.NewVersionedSecretBox(func() []connector.SecretKey {
		snapshot := s.runtime.Current()
		if snapshot == nil {
			return nil
		}

		configured := snapshot.State.Settings

		keys := make([]connector.SecretKey, 0, len(configured.ConnectorEncryptionKeys)+1)
		for version, value := range configured.ConnectorEncryptionKeys {
			parsed, err := strconv.ParseUint(version, 10, 64)
			if err == nil {
				keys = append(keys, connector.SecretKey{Version: parsed, Value: value})
			}
		}

		if len(keys) == 0 && configured.ConnectorEncryptionSecret != "" {
			keys = append(keys, connector.SecretKey{
				Version: configured.ConnectorEncryptionSecretVersion,
				Value:   configured.ConnectorEncryptionSecret,
			})
		}

		slices.SortFunc(keys, func(left, right connector.SecretKey) int {
			return cmp.Compare(right.Version, left.Version)
		})

		return keys
	})
}

func (s *OIDCSigningKeyStore) Current(
	ctx context.Context,
	now time.Time,
) (oidcprovider.SigningKeyState, []oidcprovider.SigningKey, error) {
	now = now.UTC()
	box := s.secretBox()

	for range 4 {
		state, err := s.readOrCreateState(ctx, now, box)
		if err != nil {
			return oidcprovider.SigningKeyState{}, nil, err
		}

		if !state.RotateAt.After(now) {
			updated, changed, rotateErr := s.rotateIfDue(ctx, state, now, box)
			if rotateErr != nil {
				return oidcprovider.SigningKeyState{}, nil, rotateErr
			}

			if !changed {
				continue
			}

			state = updated
		}

		keyIDs := []string{state.CurrentID}
		if state.PreviousID != "" && now.Before(state.PreviousUntil) {
			keyIDs = append(keyIDs, state.PreviousID)
		}

		keys := make([]oidcprovider.SigningKey, 0, len(keyIDs))
		for _, keyID := range keyIDs {
			key, loadErr := s.readKey(ctx, keyID, box)
			if loadErr != nil {
				return oidcprovider.SigningKeyState{}, nil, loadErr
			}

			keys = append(keys, key)
		}

		return oidcprovider.SigningKeyState{
			CurrentID: state.CurrentID, PreviousID: state.PreviousID,
			PreviousUntil: state.PreviousUntil.UTC(), RotateAt: state.RotateAt.UTC(),
		}, keys, nil
	}

	return oidcprovider.SigningKeyState{}, nil, errors.New("OIDC signing key rotation did not converge")
}

func (s *OIDCSigningKeyStore) Retained(
	ctx context.Context,
	keyID string,
) (oidcprovider.SigningKey, bool, error) {
	if keyID == "" {
		return oidcprovider.SigningKey{}, false, nil
	}

	var value oidcSigningKeyDTO

	err := s.collection.FindOne(ctx, bson.M{"kind": oidcSigningKeyKind, "id": keyID}).
		Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return oidcprovider.SigningKey{}, false, nil
	}

	if err != nil {
		return oidcprovider.SigningKey{}, false, err
	}

	key, err := s.readKey(ctx, keyID, s.secretBox())

	return key, err == nil, err
}

func (s *OIDCSigningKeyStore) rotateIfDue(
	ctx context.Context,
	state oidcSigningStateDTO,
	now time.Time,
	box *connector.SecretBox,
) (oidcSigningStateDTO, bool, error) {
	next, err := nextOIDCSigningKeyID(state.CurrentID)
	if err != nil {
		return oidcSigningStateDTO{}, false, err
	}

	if err = s.ensureKey(ctx, next, now, box); err != nil {
		return oidcSigningStateDTO{}, false, err
	}

	rotated := s.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"_id": oidcSigningStateID, "kind": oidcSigningStateKind,
			"current_id": state.CurrentID, "rotate_at": bson.M{"$lte": now},
		},
		bson.M{
			"$set": bson.M{
				"previous_id":    state.CurrentID,
				"previous_until": now.Add(oidcprovider.SigningOverlapWindow),
				"current_id":     next,
				"rotate_at":      now.Add(oidcprovider.SigningRotationPeriod),
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)

	var updated oidcSigningStateDTO
	if err = rotated.Decode(&updated); errors.Is(err, mongo.ErrNoDocuments) {
		return state, false, nil
	}

	if err != nil {
		return oidcSigningStateDTO{}, false, err
	}

	return updated, true, nil
}

func (s *OIDCSigningKeyStore) readOrCreateState(
	ctx context.Context,
	now time.Time,
	box *connector.SecretBox,
) (oidcSigningStateDTO, error) {
	var state oidcSigningStateDTO

	err := s.collection.FindOne(ctx, bson.M{"_id": oidcSigningStateID, "kind": oidcSigningStateKind}).
		Decode(&state)
	if err == nil {
		return state, nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return oidcSigningStateDTO{}, err
	}

	firstKeyID := "house-oidc-1"
	if err = s.ensureKey(ctx, firstKeyID, now, box); err != nil {
		return oidcSigningStateDTO{}, err
	}

	initial := oidcSigningStateDTO{
		ID: oidcSigningStateID, Kind: oidcSigningStateKind,
		CurrentID: firstKeyID, RotateAt: now.Add(oidcprovider.SigningRotationPeriod),
	}
	if _, err = s.collection.InsertOne(ctx, initial); err != nil &&
		!mongo.IsDuplicateKeyError(err) {
		return oidcSigningStateDTO{}, err
	}

	err = s.collection.FindOne(ctx, bson.M{"_id": oidcSigningStateID, "kind": oidcSigningStateKind}).
		Decode(&state)

	return state, err
}

func (s *OIDCSigningKeyStore) ensureKey(
	ctx context.Context,
	keyID string,
	now time.Time,
	box *connector.SecretBox,
) error {
	var existing oidcSigningKeyDTO

	err := s.collection.FindOne(ctx, bson.M{"kind": oidcSigningKeyKind, "id": keyID}).
		Decode(&existing)
	if err == nil {
		return nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}

	seed := make([]byte, ed25519.SeedSize)
	if _, err = rand.Read(seed); err != nil {
		return err
	}

	encrypted, err := box.Encrypt(keyID, "private_key", base64.RawURLEncoding.EncodeToString(seed))
	if err != nil {
		return fmt.Errorf("encrypt OIDC signing key: %w", err)
	}

	_, err = s.collection.InsertOne(ctx, oidcSigningKeyDTO{
		Kind: oidcSigningKeyKind, ID: keyID, Encrypted: encrypted, CreatedAt: now,
	})
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}

	return err
}

func (s *OIDCSigningKeyStore) readKey(
	ctx context.Context,
	keyID string,
	box *connector.SecretBox,
) (oidcprovider.SigningKey, error) {
	var value oidcSigningKeyDTO
	if err := s.collection.FindOne(ctx, bson.M{"kind": oidcSigningKeyKind, "id": keyID}).
		Decode(&value); err != nil {
		return oidcprovider.SigningKey{}, err
	}

	encoded, err := box.Decrypt(keyID, "private_key", value.Encrypted)
	if err != nil {
		return oidcprovider.SigningKey{}, fmt.Errorf("decrypt OIDC signing key: %w", err)
	}

	seed, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(seed) != ed25519.SeedSize {
		return oidcprovider.SigningKey{}, errors.New("invalid OIDC signing key material")
	}

	return oidcprovider.SigningKey{
		ID: keyID, Private: ed25519.NewKeyFromSeed(seed),
	}, nil
}

func nextOIDCSigningKeyID(current string) (string, error) {
	const prefix = "house-oidc-"
	if !strings.HasPrefix(current, prefix) {
		return "", errors.New("invalid OIDC signing key ID")
	}

	version, err := strconv.ParseUint(strings.TrimPrefix(current, prefix), 10, 64)
	if err != nil || version == ^uint64(0) {
		return "", errors.New("invalid OIDC signing key version")
	}

	return fmt.Sprintf("%s%d", prefix, version+1), nil
}
