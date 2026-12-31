package mongo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// AddressUsage counts the stored data that relies on the public address.
type AddressUsage struct {
	Passkeys, PasswordLinks, Applications, GitHubConnectors, CalendarFeeds, PushSubscriptions int64
}

type AddressUsageRepository struct{ db *Database }

func NewAddressUsageRepository(db *Database) *AddressUsageRepository {
	return &AddressUsageRepository{db: db}
}

func (r *AddressUsageRepository) Count(ctx context.Context, now time.Time) (AddressUsage, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var usage AddressUsage

	for _, count := range []struct {
		target     *int64
		collection string
		filter     bson.M
	}{
		{&usage.Passkeys, authenticatorRecordsCollection, bson.M{}},
		{&usage.PasswordLinks, accountPasswordLinksCollection, bson.M{"expires_at": bson.M{"$gt": now.UTC()}}},
		{&usage.Applications, oauthCollection, bson.M{"kind": oauthKindOIDCClient, "archived_at": nil}},
		{&usage.GitHubConnectors, "connectors", bson.M{
			"provider": "github", "archived_at": nil, "config.callbackUrl": bson.M{"$gt": ""},
		}},
		{&usage.CalendarFeeds, calendarFeedsCollection, bson.M{"token_hash": bson.M{"$type": "string"}}},
		{&usage.PushSubscriptions, "notification_subscriptions", bson.M{"revoked_at": nil}},
	} {
		value, err := r.db.DB.Collection(count.collection).CountDocuments(ctx, count.filter)
		if err != nil {
			return AddressUsage{}, mapError(err)
		}

		*count.target = value
	}

	return usage, nil
}
