package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d *Database) organizationListWorkspace(ctx context.Context, owner, listID string) (string, error) {
	var list organizationListDTO
	if err := d.DB.Collection("organization_lists").FindOne(ctx, bson.M{
		"owner_id": owner, "id": listID, "archived_at": nil,
	}).Decode(&list); err != nil {
		return "", mapError(err)
	}

	if list.SpaceID == "" {
		return "", domain.ErrInvalid
	}

	return list.SpaceID, nil
}

func organizationItemOperation(previous, next *time.Time) string {
	switch {
	case previous == nil && next != nil:
		return "archived"
	case previous != nil && next == nil:
		return "restored"
	default:
		return "updated"
	}
}
