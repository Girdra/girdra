package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	accountsCollection             = "accounts"
	accountPasswordLinksCollection = "account_password_links"
)

type accountDTO struct {
	Email             string    `bson:"_id"`
	PasswordHash      string    `bson:"password_hash"`
	PasswordChangedAt time.Time `bson:"password_changed_at"`
	CreatedAt         time.Time `bson:"created_at"`
}

type accountLinkDTO struct {
	TokenHash string    `bson:"_id"`
	Email     string    `bson:"email"`
	Purpose   string    `bson:"purpose"`
	CreatedAt time.Time `bson:"created_at"`
	ExpiresAt time.Time `bson:"expires_at"`
}

func accountPasswordLinkIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "email", Value: 1}}},
		{
			Keys:    bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(0),
		},
	}
}

// AccountRepository stores the local accounts and their password links.
type AccountRepository struct {
	db       *Database
	accounts *mongo.Collection
	links    *mongo.Collection
}

func NewAccountRepository(db *Database) *AccountRepository {
	return &AccountRepository{
		db:       db,
		accounts: db.DB.Collection(accountsCollection),
		links:    db.DB.Collection(accountPasswordLinksCollection),
	}
}

func (r *AccountRepository) Get(ctx context.Context, email string) (account.Account, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value accountDTO
	if err := r.accounts.FindOne(ctx, bson.M{"_id": email}).Decode(&value); err != nil {
		return account.Account{}, mapError(err)
	}

	return account.Account{
		Email: value.Email, PasswordHash: value.PasswordHash,
		PasswordChangedAt: value.PasswordChangedAt.UTC(), CreatedAt: value.CreatedAt.UTC(),
	}, nil
}

func (r *AccountRepository) Create(ctx context.Context, value account.Account) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.accounts.InsertOne(ctx, accountDTO{
		Email: value.Email, PasswordHash: value.PasswordHash,
		PasswordChangedAt: value.PasswordChangedAt.UTC(), CreatedAt: value.CreatedAt.UTC(),
	})

	return mapError(err)
}

func (r *AccountRepository) ReplacePasswordHash(ctx context.Context, email, previous, next string) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.accounts.UpdateOne(
		ctx,
		bson.M{"_id": email, "password_hash": previous},
		bson.M{"$set": bson.M{"password_hash": next}},
	)

	return mapError(err)
}

func (r *AccountRepository) SetPassword(ctx context.Context, email, hash string, at time.Time) error {
	return r.db.withTransaction(ctx, func(ctx context.Context) error {
		return r.setPassword(ctx, email, hash, at)
	})
}

func (r *AccountRepository) setPassword(ctx context.Context, email, hash string, at time.Time) error {
	if _, err := r.accounts.UpdateOne(
		ctx,
		bson.M{"_id": email},
		bson.M{
			"$set":         bson.M{"password_hash": hash, "password_changed_at": at.UTC()},
			"$setOnInsert": bson.M{"created_at": at.UTC()},
		},
		options.UpdateOne().SetUpsert(true),
	); err != nil {
		return err
	}

	_, err := r.links.DeleteMany(ctx, bson.M{"email": email})

	return err
}

func (r *AccountRepository) Delete(ctx context.Context, email string) error {
	return r.db.withTransaction(ctx, func(ctx context.Context) error {
		if _, err := r.accounts.DeleteOne(ctx, bson.M{"_id": email}); err != nil {
			return err
		}

		_, err := r.links.DeleteMany(ctx, bson.M{"email": email})

		return err
	})
}

func (r *AccountRepository) CreateLink(ctx context.Context, value account.Link, replace bool) error {
	return r.db.withTransaction(ctx, func(ctx context.Context) error {
		if replace {
			if _, err := r.links.DeleteMany(ctx, bson.M{"email": value.Email}); err != nil {
				return err
			}
		}

		_, err := r.links.InsertOne(ctx, accountLinkDTO{
			TokenHash: value.TokenHash, Email: value.Email, Purpose: string(value.Purpose),
			CreatedAt: value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
		})

		return err
	})
}

// usableLink also checks the date: the TTL index deletes with a delay.
func usableLink(tokenHash string, now time.Time) bson.M {
	return bson.M{"_id": tokenHash, "expires_at": bson.M{"$gt": now.UTC()}}
}

func accountLinkFromDTO(value accountLinkDTO) account.Link {
	return account.Link{
		TokenHash: value.TokenHash, Email: value.Email, Purpose: account.Purpose(value.Purpose),
		CreatedAt: value.CreatedAt.UTC(), ExpiresAt: value.ExpiresAt.UTC(),
	}
}

func (r *AccountRepository) FindLink(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (account.Link, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value accountLinkDTO
	if err := r.links.FindOne(ctx, usableLink(tokenHash, now)).Decode(&value); err != nil {
		return account.Link{}, mapError(err)
	}

	return accountLinkFromDTO(value), nil
}

func (r *AccountRepository) RedeemLink(
	ctx context.Context,
	tokenHash, passwordHash string,
	now time.Time,
) (account.Link, error) {
	var value accountLinkDTO

	err := r.db.withTransaction(ctx, func(ctx context.Context) error {
		value = accountLinkDTO{}
		if err := r.links.FindOneAndDelete(ctx, usableLink(tokenHash, now)).Decode(&value); err != nil {
			return err
		}

		return r.setPassword(ctx, value.Email, passwordHash, now)
	})
	if err != nil {
		return account.Link{}, err
	}

	return accountLinkFromDTO(value), nil
}
