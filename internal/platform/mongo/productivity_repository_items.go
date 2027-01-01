package mongo

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type organizationItemDTO struct {
	ID                         string                    `bson:"id"`
	PublicID                   string                    `bson:"public_id,omitempty"`
	ListID                     string                    `bson:"list_id"`
	OwnerID                    string                    `bson:"owner_id"`
	WorkspaceID                string                    `bson:"workspace_id"`
	Type                       string                    `bson:"type"`
	Title                      string                    `bson:"title"`
	Description                string                    `bson:"description"`
	Status                     string                    `bson:"status"`
	StatusChangedAt            *time.Time                `bson:"status_changed_at,omitempty"`
	Order                      int                       `bson:"order"`
	ParentID                   string                    `bson:"parent_id,omitempty"`
	DueAt                      *time.Time                `bson:"due_at"`
	CompletedAt                *time.Time                `bson:"completed_at"`
	Owner                      string                    `bson:"owner"`
	Assignees                  []string                  `bson:"assignees,omitempty"`
	Resource                   *resourceRefDTO           `bson:"resource"`
	Priority                   string                    `bson:"priority,omitempty"`
	Tags                       []string                  `bson:"tags,omitempty"`
	Fields                     map[string]customValueDTO `bson:"fields"`
	ShowPullRequestBadge       *bool                     `bson:"show_pull_request_badge,omitempty"`
	Checklists                 []checklistDTO            `bson:"checklists,omitempty"`
	Relations                  []map[string]any          `bson:"relations,omitempty"`
	Provenance                 string                    `bson:"provenance"`
	IdempotencyKey             string                    `bson:"idempotency_key,omitempty"`
	IdempotencyFingerprint     string                    `bson:"idempotency_fingerprint,omitempty"`
	Version                    uint64                    `bson:"version"`
	GitHubIssueSourceVersion   uint64                    `bson:"github_issue_source_version,omitempty"`
	GitHubIssueProjectedStatus string                    `bson:"github_issue_projected_status,omitempty"`
	ArchivedAt                 *time.Time                `bson:"archived_at"`
	CreatedAt                  *time.Time                `bson:"created_at"`
	UpdatedAt                  *time.Time                `bson:"updated_at"`
}

func (r *ProductivityRepository) CreateItem(ctx context.Context, v productivity.Item) error {
	return r.createItem(ctx, v, false)
}

// CreateImportedItem stores an item with its existing public ID and advances
// the corresponding sequence in the same transaction as the item.
func (r *ProductivityRepository) CreateImportedItem(ctx context.Context, v productivity.Item) error {
	return r.createItem(ctx, v, true)
}

func (r *ProductivityRepository) createItem(
	ctx context.Context,
	v productivity.Item,
	imported bool,
) error {
	var (
		prefix   string
		sequence int64
	)

	if imported {
		var err error

		prefix, sequence, err = productivity.ParseItemPublicID(v.PublicID)
		if err != nil {
			return err
		}

		if strings.TrimSpace(v.OwnerID) == "" {
			return domain.ErrInvalid
		}
	}

	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, v.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"item",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			item := v
			if imported {
				if err := r.advanceImportedItemSequence(transactionCtx, item.OwnerID, prefix, sequence); err != nil {
					return err
				}
			} else if item.PublicID == "" {
				prefix, prefixErr := r.db.itemPrefixForList(transactionCtx, item.OwnerID, item.ListID)
				if prefixErr != nil {
					return prefixErr
				}

				publicID, publicIDErr := r.NextItemPublicIDForPrefix(transactionCtx, item.OwnerID, prefix)
				if publicIDErr != nil {
					return publicIDErr
				}

				item.PublicID = publicID
			}

			_, insertErr := r.items.InsertOne(transactionCtx, itemDTO(item))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetItem(ctx context.Context, owner, id string) (productivity.Item, error) {
	var d organizationItemDTO

	err := r.items.FindOne(ctx, bson.M{
		"owner_id": owner, "id": id, "type": bson.M{"$ne": "resource"},
	}).Decode(&d)
	if err != nil {
		return productivity.Item{}, mapError(err)
	}

	return itemFromDTO(d), nil
}

func (r *ProductivityRepository) GetItemByIdempotencyKey(
	ctx context.Context,
	owner, listID, key string,
) (productivity.Item, error) {
	var d organizationItemDTO

	err := r.items.FindOne(ctx, bson.M{
		"owner_id": owner, "list_id": listID, "idempotency_key": key,
		"type": bson.M{"$ne": "resource"},
	}).Decode(&d)
	if err != nil {
		return productivity.Item{}, mapError(err)
	}

	return itemFromDTO(d), nil
}

// GetItemByPublicID reads an item by its public identifier, served by the
// (owner_id, public_id) index.
func (r *ProductivityRepository) GetItemByPublicID(
	ctx context.Context,
	owner, publicID string,
) (productivity.Item, error) {
	var d organizationItemDTO

	err := r.items.FindOne(ctx, bson.M{
		"owner_id": owner, "public_id": publicID, "type": bson.M{"$ne": "resource"},
	}).Decode(&d)
	if err != nil {
		return productivity.Item{}, mapError(err)
	}

	return itemFromDTO(d), nil
}

func (r *ProductivityRepository) GetItemsByIDs(
	ctx context.Context,
	owner string,
	ids []string,
) ([]productivity.Item, error) {
	if len(ids) == 0 {
		return []productivity.Item{}, nil
	}

	cur, err := r.items.Find(ctx, bson.M{
		"owner_id": owner,
		"id":       bson.M{"$in": ids},
		"type":     bson.M{"$ne": "resource"},
	})
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var docs []organizationItemDTO
	if err = cur.All(ctx, &docs); err != nil {
		return nil, err
	}

	items := make([]productivity.Item, len(docs))
	for index := range docs {
		items[index] = itemFromDTO(docs[index])
	}

	return items, nil
}

// SearchItems searches item content, comments and attachment names through
// owner-scoped MongoDB text indexes.
func (r *ProductivityRepository) ListStatusAgeItems(
	ctx context.Context,
	owner, listID, status string,
	cutoff time.Time,
	cursor string,
	limit int,
) (productivity.StatusAgeItemPage, error) {
	if limit < 1 || limit > 200 || cutoff.IsZero() {
		return productivity.StatusAgeItemPage{}, domain.ErrInvalid
	}

	filter := bson.M{
		"owner_id":          owner,
		"list_id":           listID,
		"status":            status,
		"archived_at":       nil,
		"type":              bson.M{"$ne": "resource"},
		"status_changed_at": bson.M{"$lte": cutoff.UTC()},
	}

	if cursor != "" {
		statusChangedAt, id, decodeErr := decodeStatusAgeCursor(cursor)
		if decodeErr != nil {
			return productivity.StatusAgeItemPage{}, domain.ErrInvalid
		}

		filter["$or"] = bson.A{
			bson.M{"status_changed_at": bson.M{"$gt": statusChangedAt}},
			bson.M{"status_changed_at": statusChangedAt, "id": bson.M{"$gt": id}},
		}
	}

	findOptions := options.Find().
		SetSort(bson.D{{Key: "status_changed_at", Value: 1}, {Key: "id", Value: 1}}).
		SetLimit(int64(limit + 1))

	cur, err := r.items.Find(ctx, filter, findOptions)
	if err != nil {
		return productivity.StatusAgeItemPage{}, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var docs []organizationItemDTO
	if err = cur.All(ctx, &docs); err != nil {
		return productivity.StatusAgeItemPage{}, err
	}

	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}

	items := make([]productivity.Item, len(docs))
	for i := range docs {
		items[i] = itemFromDTO(docs[i])
	}

	nextCursor := ""

	if len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeStatusAgeCursor(last.StatusChangedAt, last.ID)
	}

	return productivity.StatusAgeItemPage{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func encodeStatusAgeCursor(statusChangedAt time.Time, id string) string {
	value := statusChangedAt.UTC().Format(time.RFC3339Nano) + "\n" + id

	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeStatusAgeCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("%w: invalid status-age cursor", domain.ErrInvalid)
	}

	parts := strings.SplitN(string(decoded), "\n", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", fmt.Errorf("%w: invalid status-age cursor", domain.ErrInvalid)
	}

	statusChangedAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil || statusChangedAt.IsZero() {
		return time.Time{}, "", fmt.Errorf("%w: invalid status-age cursor", domain.ErrInvalid)
	}

	return statusChangedAt.UTC(), parts[1], nil
}

//nolint:dupl
func (r *ProductivityRepository) ListItems(
	ctx context.Context,
	owner, listID string,
	f productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	filter := bson.M{
		"owner_id": owner, "list_id": listID, "type": bson.M{"$ne": "resource"},
	}

	if f.Archived != nil {
		if *f.Archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		} else {
			filter["archived_at"] = nil
		}
	}

	if f.HasParent != nil {
		if *f.HasParent {
			filter["parent_id"] = bson.M{"$nin": []any{"", nil}}
		} else {
			filter["$or"] = []bson.M{{"parent_id": ""}, {"parent_id": bson.M{"$exists": false}}}
		}
	}

	if f.ParentID != "" {
		filter["parent_id"] = f.ParentID
	}

	cur, err := r.items.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var ds []organizationItemDTO
	if err = cur.All(ctx, &ds); err != nil {
		return nil, err
	}

	out := make([]productivity.Item, len(ds))
	for i := range ds {
		out[i] = itemFromDTO(ds[i])
	}

	return out, nil
}

func (r *ProductivityRepository) SearchRelationChoiceItems(
	ctx context.Context,
	owner, query string,
	limit int,
) ([]productivity.Item, error) {
	filter := bson.M{
		"owner_id": owner, "archived_at": nil, "type": bson.M{"$ne": "resource"},
		"$or": bson.A{
			bson.M{"title": bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}},
			bson.M{"public_id": bson.M{"$regex": regexp.QuoteMeta(query), "$options": "i"}},
		},
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$lookup", Value: bson.M{
			"from": "organization_lists", "localField": "list_id", "foreignField": "id", "as": "list",
		}}},
		{{Key: "$match", Value: bson.M{"list": bson.M{"$elemMatch": bson.M{"owner_id": owner, "archived_at": nil}}}}},
		{{Key: "$limit", Value: limit}},
		{{Key: "$project", Value: bson.M{"list": 0}}},
	}

	cur, err := r.items.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var docs []organizationItemDTO
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}

	out := make([]productivity.Item, len(docs))
	for i := range docs {
		out[i] = itemFromDTO(docs[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateItem(ctx context.Context, v productivity.Item) error {
	if v.PublicID == "" {
		current, err := r.GetItem(ctx, v.OwnerID, v.ID)
		if err != nil {
			return err
		}

		v.PublicID = current.PublicID
	}

	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, v.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"item",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			result, replaceErr := r.items.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				itemDTO(v),
			)
			if replaceErr != nil {
				return mapError(replaceErr)
			}

			if result.MatchedCount == 0 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}

func (r *ProductivityRepository) BulkUpdateItems(ctx context.Context, items []productivity.Item) error {
	if len(items) == 0 {
		return domain.ErrInvalid
	}

	first := items[0]

	workspaceID, err := r.itemWorkspace(ctx, first.OwnerID, first.ListID)
	if err != nil {
		return err
	}

	models := make([]mongo.WriteModel, len(items))

	mutations := make([]syncMutation, len(items))
	for index, item := range items {
		if item.OwnerID != first.OwnerID || item.ListID != first.ListID {
			return domain.ErrInvalid
		}

		models[index] = mongo.NewReplaceOneModel().
			SetFilter(bson.M{
				"owner_id":    item.OwnerID,
				"id":          item.ID,
				"version":     item.Version - 1,
				"archived_at": nil,
				"type":        bson.M{"$ne": "resource"},
			}).
			SetReplacement(itemDTO(item))
		mutations[index] = syncMutation{
			entity: "item", entityID: item.ID, version: item.Version, operation: "updated",
		}
	}

	_, err = r.syncJournal.MutateMany(
		ctx,
		first.OwnerID,
		workspaceID,
		mutations,
		func(transactionCtx context.Context) error {
			result, writeErr := r.items.BulkWrite(
				transactionCtx,
				models,
				options.BulkWrite().SetOrdered(true),
			)
			if writeErr != nil {
				return mapError(writeErr)
			}

			if result.MatchedCount != int64(len(items)) {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}

func itemDTO(v productivity.Item) organizationItemDTO {
	// Standard properties are stored once, outside the custom field map.
	fields := make(map[string]productivity.CustomValue, len(v.Fields))
	for key, value := range v.Fields {
		fields[key] = value
	}

	priority := fields[productivity.StandardPriorityFieldID(v.ListID)].Option
	tags := fields[productivity.StandardTagsFieldID(v.ListID)].Options
	delete(fields, productivity.StandardPriorityFieldID(v.ListID))
	delete(fields, productivity.StandardTagsFieldID(v.ListID))

	return organizationItemDTO{
		ID:              v.ID,
		PublicID:        v.PublicID,
		ListID:          v.ListID,
		OwnerID:         v.OwnerID,
		Type:            v.Type,
		Title:           v.Title,
		Description:     v.Description,
		Status:          v.Status,
		StatusChangedAt: utcPtr(v.StatusChangedAt),
		Order:           v.Order,
		ParentID:        v.ParentID,
		DueAt:           v.DueAt,
		CompletedAt:     v.CompletedAt,
		Owner:           v.Owner,
		Assignees:       v.Assignees,
		Resource:        convertBSONModel[*productivity.ResourceRef, *resourceRefDTO](v.Resource),
		Fields: convertBSONModel[map[string]productivity.CustomValue, map[string]customValueDTO](
			fields,
		),
		Priority: priority, Tags: tags,
		ShowPullRequestBadge:       boolPointer(v.ShowPullRequestBadge),
		Checklists:                 convertBSONModel[[]productivity.Checklist, []checklistDTO](v.Checklists),
		Provenance:                 v.Provenance,
		IdempotencyKey:             v.IdempotencyKey,
		IdempotencyFingerprint:     v.IdempotencyFingerprint,
		Version:                    v.Version,
		GitHubIssueSourceVersion:   v.GitHubIssueSourceVersion,
		GitHubIssueProjectedStatus: v.GitHubIssueProjectedStatus,
		ArchivedAt:                 v.ArchivedAt,
		CreatedAt:                  utcPtr(v.CreatedAt),
		UpdatedAt:                  utcPtr(v.UpdatedAt),
	}
}
func boolPointer(value bool) *bool { return &value }
func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}

	return *value
}

func itemFromDTO(v organizationItemDTO) productivity.Item {
	statusChangedAt := time.Time{}
	if v.StatusChangedAt != nil {
		statusChangedAt = v.StatusChangedAt.UTC()
	}

	fields := convertBSONModel[map[string]customValueDTO, map[string]productivity.CustomValue](v.Fields)
	if fields == nil {
		fields = map[string]productivity.CustomValue{}
	}

	if v.Priority != "" {
		fields[productivity.StandardPriorityFieldID(v.ListID)] = productivity.CustomValue{
			Type:   productivity.FieldSelect,
			Option: v.Priority,
		}
	}

	if len(v.Tags) > 0 {
		fields[productivity.StandardTagsFieldID(v.ListID)] = productivity.CustomValue{
			Type:    productivity.FieldTags,
			Options: v.Tags,
		}
	}

	return productivity.Item{
		ID:                         v.ID,
		PublicID:                   v.PublicID,
		ListID:                     v.ListID,
		OwnerID:                    v.OwnerID,
		Type:                       v.Type,
		Title:                      v.Title,
		Description:                v.Description,
		Status:                     v.Status,
		StatusChangedAt:            statusChangedAt,
		Order:                      v.Order,
		ParentID:                   v.ParentID,
		DueAt:                      v.DueAt,
		CompletedAt:                v.CompletedAt,
		Owner:                      v.Owner,
		Assignees:                  v.Assignees,
		Resource:                   convertBSONModel[*resourceRefDTO, *productivity.ResourceRef](v.Resource),
		Fields:                     fields,
		ShowPullRequestBadge:       boolValue(v.ShowPullRequestBadge, true),
		Checklists:                 convertBSONModel[[]checklistDTO, []productivity.Checklist](v.Checklists),
		Provenance:                 v.Provenance,
		IdempotencyKey:             v.IdempotencyKey,
		IdempotencyFingerprint:     v.IdempotencyFingerprint,
		Version:                    v.Version,
		GitHubIssueSourceVersion:   v.GitHubIssueSourceVersion,
		GitHubIssueProjectedStatus: v.GitHubIssueProjectedStatus,
		Archive:                    domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:                  utc(v.CreatedAt),
		UpdatedAt:                  utc(v.UpdatedAt),
	}
}

func (r *ProductivityRepository) itemWorkspace(ctx context.Context, owner, listID string) (string, error) {
	return r.db.organizationListWorkspace(ctx, owner, listID)
}
