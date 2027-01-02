package mongo

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type itemCommentDTO struct {
	ID         string     `bson:"id"`
	OwnerID    string     `bson:"owner_id"`
	ItemID     string     `bson:"item_id"`
	Body       string     `bson:"body"`
	Author     string     `bson:"author"`
	Visibility string     `bson:"visibility,omitempty"`
	ParentID   string     `bson:"parent_id,omitempty"`
	VisitorID  string     `bson:"visitor_id,omitempty"`
	Login      string     `bson:"visitor_login,omitempty"`
	AvatarURL  string     `bson:"visitor_avatar_url,omitempty"`
	Version    uint64     `bson:"version"`
	ArchivedAt *time.Time `bson:"archived_at,omitempty"`
	CreatedAt  time.Time  `bson:"created_at"`
	UpdatedAt  time.Time  `bson:"updated_at"`
}

func itemCommentDocument(v productivity.ItemComment) itemCommentDTO {
	dto := itemCommentDTO{
		ID: v.ID, OwnerID: v.OwnerID, ItemID: v.ItemID, Body: v.Body, Author: v.Author,
		Visibility: string(v.Visibility), ParentID: v.ParentID,
		Version: v.Version, ArchivedAt: v.ArchivedAt, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
	if v.Visitor != nil {
		dto.VisitorID, dto.Login, dto.AvatarURL = v.Visitor.ID, v.Visitor.Login, v.Visitor.AvatarURL
	}

	return dto
}

func (d itemCommentDTO) itemComment() productivity.ItemComment {
	comment := productivity.ItemComment{
		ID: d.ID, OwnerID: d.OwnerID, ItemID: d.ItemID, Body: d.Body, Author: d.Author,
		Visibility: productivity.CommentVisibility(d.Visibility), ParentID: d.ParentID,
		Version: d.Version, ArchivedAt: d.ArchivedAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
	// A comment stored before the public thread existed is internal.
	if comment.Visibility != productivity.CommentPublic {
		comment.Visibility = productivity.CommentInternal
	}

	if d.VisitorID != "" {
		comment.Visitor = &productivity.CommentVisitor{ID: d.VisitorID, Login: d.Login, AvatarURL: d.AvatarURL}
	}

	return comment
}

// ListPublicItemComments reads the public thread. The filter asks for the
// explicit value: a comment without a visibility never matches.
func (r *ProductivityRepository) ListPublicItemComments(
	ctx context.Context,
	owner, itemID string,
	limit int,
) ([]productivity.ItemComment, error) {
	docs, err := r.itemComments.Find(ctx, bson.M{
		"owner_id": owner, "item_id": itemID, "visibility": string(productivity.CommentPublic), "archived_at": nil,
	}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "id", Value: 1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = docs.Close(ctx) }()

	out := make([]productivity.ItemComment, 0, limit)

	for docs.Next(ctx) {
		var dto itemCommentDTO
		if err = docs.Decode(&dto); err != nil {
			return nil, mapError(err)
		}

		out = append(out, dto.itemComment())
	}

	return out, mapError(docs.Err())
}

func (r *ProductivityRepository) CreateItemComment(ctx context.Context, v productivity.ItemComment) error {
	item, err := r.GetItem(ctx, v.OwnerID, v.ItemID)
	if err != nil {
		return err
	}

	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, item.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"item_comment",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.itemComments.InsertOne(transactionCtx, itemCommentDocument(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetItemComment(
	ctx context.Context,
	owner, id string,
) (productivity.ItemComment, error) {
	var dto itemCommentDTO
	if err := r.itemComments.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&dto); err != nil {
		return productivity.ItemComment{}, mapError(err)
	}

	return dto.itemComment(), nil
}

func (r *ProductivityRepository) ListItemComments(
	ctx context.Context,
	owner, itemID, query string,
	archived bool,
	after string,
	limit int,
) (productivity.ItemCommentPage, error) {
	filter := bson.M{"owner_id": owner, "item_id": itemID}
	if archived {
		filter["archived_at"] = bson.M{"$ne": nil}
	} else {
		filter["archived_at"] = nil
	}

	if query != "" {
		filter["body"] = bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}
	}

	if after != "" {
		position, err := decodeItemCommentCursor(after)
		if err != nil {
			return productivity.ItemCommentPage{}, err
		}

		filter["$or"] = bson.A{
			bson.M{"created_at": bson.M{"$gt": position.CreatedAt}},
			bson.M{"created_at": position.CreatedAt, "id": bson.M{"$gt": position.ID}},
		}
	}

	docs, err := r.itemComments.Find(ctx, filter, options.Find().SetSort(bson.D{
		{Key: "created_at", Value: 1}, {Key: "id", Value: 1},
	}).SetLimit(int64(limit+1)))
	if err != nil {
		return productivity.ItemCommentPage{}, mapError(err)
	}
	defer func() {
		_ = docs.Close(ctx)
	}()

	result := make([]productivity.ItemComment, 0, limit)
	nextCursor := ""

	for docs.Next(ctx) {
		var dto itemCommentDTO
		if err = docs.Decode(&dto); err != nil {
			return productivity.ItemCommentPage{}, mapError(err)
		}

		if len(result) == limit {
			nextCursor = encodeItemCommentCursor(result[len(result)-1])

			break
		}

		result = append(result, dto.itemComment())
	}

	if err = docs.Err(); err != nil {
		return productivity.ItemCommentPage{}, mapError(err)
	}

	return productivity.ItemCommentPage{Items: result, NextCursor: nextCursor}, nil
}

type itemCommentCursor struct {
	CreatedAt time.Time `json:"createdAt"`
	ID        string    `json:"id"`
}

func encodeItemCommentCursor(comment productivity.ItemComment) string {
	encoded, _ := json.Marshal(itemCommentCursor{CreatedAt: comment.CreatedAt, ID: comment.ID})

	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeItemCommentCursor(value string) (itemCommentCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return itemCommentCursor{}, fmt.Errorf("%w: invalid comment cursor", domain.ErrInvalid)
	}

	var cursor itemCommentCursor
	if err = json.Unmarshal(raw, &cursor); err != nil || cursor.ID == "" || cursor.CreatedAt.IsZero() {
		return itemCommentCursor{}, fmt.Errorf("%w: invalid comment cursor", domain.ErrInvalid)
	}

	return cursor, nil
}

func (r *ProductivityRepository) UpdateItemComment(ctx context.Context, v productivity.ItemComment) error {
	item, err := r.GetItem(ctx, v.OwnerID, v.ItemID)
	if err != nil {
		return err
	}

	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, item.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"item_comment",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			result, updateErr := r.itemComments.UpdateOne(transactionCtx, bson.M{
				"owner_id": v.OwnerID, "item_id": v.ItemID, "id": v.ID, "version": v.Version - 1,
			}, bson.M{"$set": bson.M{
				"body": v.Body, "version": v.Version, "updated_at": v.UpdatedAt, "archived_at": v.ArchivedAt,
			}})
			if updateErr != nil {
				return mapError(updateErr)
			}

			if result.MatchedCount != 1 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}
