package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/live"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	syncJournalRetention        = time.Hour
	maxSyncReconciliationEvents = 500
)

type syncCounterDTO struct {
	OwnerID     string    `bson:"owner_id"`
	WorkspaceID string    `bson:"workspace_id"`
	Seq         uint64    `bson:"seq"`
	UpdatedAt   time.Time `bson:"updated_at"`
}

type syncItemHeadDTO struct {
	OwnerID      string     `bson:"owner_id"`
	WorkspaceID  string     `bson:"workspace_id"`
	Entity       string     `bson:"entity"`
	EntityID     string     `bson:"entity_id"`
	Version      uint64     `bson:"version"`
	UpdatedAt    *time.Time `bson:"updated_at,omitempty"`
	ArchivedAt   *time.Time `bson:"archived_at,omitempty"`
	ScopeRevoked bool       `bson:"scope_revoked"`
}

type syncItemStateDTO struct {
	ID         string     `bson:"id"`
	ListID     string     `bson:"list_id"`
	Version    uint64     `bson:"version"`
	CreatedAt  *time.Time `bson:"created_at"`
	UpdatedAt  *time.Time `bson:"updated_at"`
	ArchivedAt *time.Time `bson:"archived_at"`
}

type journalEventDTO struct {
	ID               string    `bson:"id"`
	OwnerID          string    `bson:"owner_id"`
	WorkspaceID      string    `bson:"workspace_id"`
	Seq              uint64    `bson:"seq"`
	Entity           string    `bson:"entity"`
	EntityID         string    `bson:"entity_id"`
	Version          uint64    `bson:"version"`
	Operation        string    `bson:"op"`
	ClientMutationID string    `bson:"client_mutation_id,omitempty"`
	OccurredAt       time.Time `bson:"occurred_at"`
}

func journalEventDocument(value live.JournalEvent) journalEventDTO {
	return journalEventDTO{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID,
		Seq: value.Seq, Entity: value.Entity, EntityID: value.EntityID,
		Version: value.Version, Operation: value.Operation, ClientMutationID: value.ClientMutationID,
		OccurredAt: value.OccurredAt.UTC(),
	}
}

func (value journalEventDTO) event() live.JournalEvent {
	return live.JournalEvent{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID,
		Seq: value.Seq, Entity: value.Entity, EntityID: value.EntityID,
		Version: value.Version, Operation: value.Operation, ClientMutationID: value.ClientMutationID,
		OccurredAt: value.OccurredAt.UTC(),
	}
}

type syncMutation struct {
	workspaceID      string
	entity           string
	entityID         string
	version          uint64
	operation        string
	clientMutationID string
}

// SyncJournal persists ordered, payload-free events. Mutate must perform the
// business write using the supplied transaction context; the event and cursor
// are committed atomically with it.
type SyncJournal struct {
	db       *Database
	events   *mongo.Collection
	counters *mongo.Collection
	heads    *mongo.Collection
	items    *mongo.Collection
	lists    *mongo.Collection
}

func NewSyncJournal(db *Database) *SyncJournal {
	return &SyncJournal{
		db:       db,
		events:   db.DB.Collection("sync_events"),
		counters: db.DB.Collection("sync_counters"),
		heads:    db.DB.Collection("sync_item_heads"),
		items:    db.DB.Collection("organization_items"),
		lists:    db.DB.Collection("organization_lists"),
	}
}

// Mutate commits the domain write, per-workspace sequence increment, and event
// in one MongoDB transaction. A failed write or event insertion rolls all three
// back. MongoDB may retry the callback; callers must keep their transaction
// callback free of external side effects.
func (j *SyncJournal) Mutate(
	ctx context.Context,
	ownerID, workspaceID, entity, entityID string,
	version uint64,
	operation, clientMutationID string,
	mutate func(context.Context) error,
) (live.JournalEvent, error) {
	events, err := j.MutateMany(
		ctx,
		ownerID,
		workspaceID,
		[]syncMutation{{
			entity: entity, entityID: entityID, version: version,
			operation: operation, clientMutationID: clientMutationID,
		}},
		mutate,
	)
	if err != nil {
		return live.JournalEvent{}, err
	}

	return events[0], nil
}

// MutateMany commits a batch command and one invalidation per changed entity
// atomically. All events share the same owner/workspace sequence.
func (j *SyncJournal) MutateMany(
	ctx context.Context,
	ownerID, workspaceID string,
	mutations []syncMutation,
	mutate func(context.Context) error,
) ([]live.JournalEvent, error) {
	if ownerID == "" || workspaceID == "" || len(mutations) == 0 || mutate == nil {
		return nil, live.ErrInvalidJournalEvent
	}

	scopedMutations := make([]syncMutation, len(mutations))
	for index, mutation := range mutations {
		mutation.workspaceID = workspaceID
		scopedMutations[index] = mutation
	}

	return j.MutateScoped(ctx, ownerID, scopedMutations, mutate)
}

// MutateScoped commits one domain command and its invalidation events, which may
// belong to different workspaces, in one MongoDB transaction.
func (j *SyncJournal) MutateScoped(
	ctx context.Context,
	ownerID string,
	mutations []syncMutation,
	mutate func(context.Context) error,
) ([]live.JournalEvent, error) {
	if mutate == nil {
		return nil, live.ErrInvalidJournalEvent
	}

	return j.MutateScopedIf(ctx, ownerID, mutations, func(transactionCtx context.Context) (bool, error) {
		if err := mutate(transactionCtx); err != nil {
			return false, err
		}

		return true, nil
	})
}

// MutateScopedIf supports idempotent commands whose callback may decide that no
// business state changed. A false result commits no journal cursor or events.
// The callback must not write business state when it returns false.
func (j *SyncJournal) MutateScopedIf(
	ctx context.Context,
	ownerID string,
	mutations []syncMutation,
	mutate func(context.Context) (bool, error),
) ([]live.JournalEvent, error) {
	if ownerID == "" || len(mutations) == 0 || mutate == nil {
		return nil, live.ErrInvalidJournalEvent
	}

	events := make([]live.JournalEvent, len(mutations))
	for index, mutation := range mutations {
		if mutation.workspaceID == "" {
			return nil, live.ErrInvalidJournalEvent
		}

		events[index] = live.NewJournalEvent(
			ownerID,
			mutation.workspaceID,
			mutation.entity,
			mutation.entityID,
			mutation.version,
			mutation.operation,
			mutation.clientMutationID,
		)
		if err := events[index].ValidateMutation(); err != nil {
			return nil, err
		}
	}

	changed := false

	err := j.db.withTransaction(ctx, func(transactionCtx context.Context) error {
		didChange, err := mutate(transactionCtx)
		if err != nil {
			return err
		}

		if !didChange {
			changed = false

			return nil
		}

		changed = true

		events, err = j.appendEventsInTransaction(transactionCtx, events)

		return err
	})
	if err != nil {
		return nil, mapError(err)
	}

	if !changed {
		return []live.JournalEvent{}, nil
	}

	return events, nil
}

func (j *SyncJournal) appendEventsInTransaction(
	ctx context.Context,
	events []live.JournalEvent,
) ([]live.JournalEvent, error) {
	for index := range events {
		now := time.Now().UTC()

		var counter syncCounterDTO
		if err := j.counters.FindOneAndUpdate(
			ctx,
			bson.M{
				"owner_id":     events[index].OwnerID,
				"workspace_id": events[index].WorkspaceID,
			},
			bson.M{
				"$inc": bson.M{"seq": 1},
				"$set": bson.M{"updated_at": now},
				"$setOnInsert": bson.M{
					"owner_id":     events[index].OwnerID,
					"workspace_id": events[index].WorkspaceID,
				},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&counter); err != nil {
			return nil, fmt.Errorf("increment sync sequence: %w", err)
		}

		events[index].Seq = counter.Seq

		events[index].OccurredAt = now
		if err := events[index].Validate(); err != nil {
			return nil, err
		}

		if err := j.updateItemHead(ctx, events[index]); err != nil {
			return nil, err
		}

		if _, err := j.events.InsertOne(ctx, journalEventDocument(events[index])); err != nil {
			return nil, fmt.Errorf("insert sync event: %w", err)
		}
	}

	return events, nil
}

func (j *SyncJournal) updateItemHead(
	ctx context.Context,
	event live.JournalEvent,
) error {
	if event.Entity != "item" {
		return nil
	}

	head := syncItemHeadDTO{
		OwnerID: event.OwnerID, WorkspaceID: event.WorkspaceID,
		Entity: event.Entity, EntityID: event.EntityID,
		Version: event.Version, ScopeRevoked: event.Operation == "scope_revoked",
	}
	if head.ScopeRevoked {
		_, err := j.heads.UpdateOne(
			ctx,
			syncItemHeadFilter(event.OwnerID, event.WorkspaceID, event.EntityID),
			bson.M{"$set": head},
			options.UpdateOne().SetUpsert(true),
		)

		return mapError(err)
	}

	var item organizationItemDTO
	if err := j.items.FindOne(ctx, bson.M{
		"id": event.EntityID, "owner_id": event.OwnerID,
	}).Decode(&item); err != nil {
		return mapError(err)
	}

	if item.Version != event.Version ||
		(item.WorkspaceID != "" && item.WorkspaceID != event.WorkspaceID &&
			event.Operation != "refetch") {
		return live.ErrInvalidJournalEvent
	}

	head.UpdatedAt = item.UpdatedAt
	head.ArchivedAt = item.ArchivedAt

	_, err := j.heads.UpdateOne(
		ctx,
		syncItemHeadFilter(event.OwnerID, event.WorkspaceID, event.EntityID),
		bson.M{"$set": bson.M{
			"owner_id": event.OwnerID, "workspace_id": event.WorkspaceID,
			"entity": event.Entity, "entity_id": event.EntityID,
			"version": event.Version, "updated_at": item.UpdatedAt,
			"archived_at": item.ArchivedAt, "scope_revoked": false,
		}},
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}

func (j *SyncJournal) ReconcileWorkspace(
	ctx context.Context,
	ownerID, workspaceID string,
	since time.Time,
) ([]string, error) {
	if ownerID == "" || workspaceID == "" || since.IsZero() {
		return nil, live.ErrInvalidJournalEvent
	}

	var reconciled []string

	err := j.db.withTransaction(ctx, func(transactionCtx context.Context) error {
		var err error

		reconciled, err = j.reconcileWorkspaceInTransaction(
			transactionCtx, ownerID, workspaceID, since,
		)

		return err
	})
	if err != nil {
		return nil, err
	}

	return reconciled, nil
}

func (j *SyncJournal) reconcileWorkspaceInTransaction(
	ctx context.Context,
	ownerID, workspaceID string,
	since time.Time,
) ([]string, error) {
	state, err := j.readWorkspaceSyncState(ctx, ownerID, workspaceID)
	if err != nil {
		return nil, err
	}

	mutations, baseline, headByID, currentByID, err := workspaceReconciliationMutations(
		workspaceID, since, state.items, state.heads,
	)
	if err != nil {
		return nil, err
	}

	for _, item := range baseline {
		if err := j.insertItemHeadBaseline(ctx, ownerID, workspaceID, item); err != nil {
			return nil, err
		}
	}

	revokedIDs := missingWorkspaceItems(state.heads, currentByID)

	remaining := maxSyncReconciliationEvents - len(mutations)
	if len(revokedIDs) > remaining {
		revokedIDs = revokedIDs[:remaining]
	}

	latestVersions, err := j.currentItemVersions(ctx, ownerID, revokedIDs)
	if err != nil {
		return nil, err
	}

	for _, itemID := range revokedIDs {
		version, exists := latestVersions[itemID]
		if !exists {
			version = headByID[itemID].Version
		}

		mutations = append(mutations, syncMutation{
			workspaceID: workspaceID, entity: "item", entityID: itemID,
			version: version, operation: "scope_revoked",
		})
	}

	if len(mutations) == 0 {
		return []string{}, nil
	}

	return j.appendReconciliationEvents(ctx, ownerID, mutations)
}

type workspaceSyncState struct {
	items []syncItemStateDTO
	heads []syncItemHeadDTO
}

func (j *SyncJournal) readWorkspaceSyncState(
	ctx context.Context,
	ownerID, workspaceID string,
) (workspaceSyncState, error) {
	listIDs, err := j.workspaceListIDs(ctx, ownerID, workspaceID)
	if err != nil {
		return workspaceSyncState{}, err
	}

	var state workspaceSyncState

	if len(listIDs) > 0 {
		cursor, err := j.items.Find(
			ctx,
			bson.M{"owner_id": ownerID, "list_id": bson.M{"$in": listIDs}},
			options.Find().SetProjection(bson.M{
				"id": 1, "list_id": 1, "version": 1, "created_at": 1,
				"updated_at": 1, "archived_at": 1,
			}).SetSort(bson.D{{Key: "id", Value: 1}}),
		)
		if err != nil {
			return workspaceSyncState{}, mapError(err)
		}

		if err := cursor.All(ctx, &state.items); err != nil {
			_ = cursor.Close(ctx)

			return workspaceSyncState{}, mapError(err)
		}

		_ = cursor.Close(ctx)
	}

	cursor, err := j.heads.Find(ctx, bson.M{
		"owner_id": ownerID, "workspace_id": workspaceID, "entity": "item",
	}, options.Find().SetSort(bson.D{{Key: "entity_id", Value: 1}}))
	if err != nil {
		return workspaceSyncState{}, mapError(err)
	}

	if err := cursor.All(ctx, &state.heads); err != nil {
		_ = cursor.Close(ctx)

		return workspaceSyncState{}, mapError(err)
	}

	_ = cursor.Close(ctx)

	return state, nil
}

func (j *SyncJournal) workspaceListIDs(
	ctx context.Context,
	ownerID, workspaceID string,
) ([]string, error) {
	cursor, err := j.lists.Find(ctx, bson.M{
		"owner_id": ownerID, "space_id": workspaceID, "archived_at": nil,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var listIDs []string

	for cursor.Next(ctx) {
		var list struct {
			ID string `bson:"id"`
		}
		if err := cursor.Decode(&list); err != nil {
			return nil, mapError(err)
		}

		listIDs = append(listIDs, list.ID)
	}

	if err := cursor.Err(); err != nil {
		return nil, mapError(err)
	}

	return listIDs, nil
}

func workspaceReconciliationMutations(
	workspaceID string,
	since time.Time,
	items []syncItemStateDTO,
	heads []syncItemHeadDTO,
) ([]syncMutation, []syncItemStateDTO, map[string]syncItemHeadDTO, map[string]syncItemStateDTO, error) {
	headByID := make(map[string]syncItemHeadDTO, len(heads))
	for _, head := range heads {
		headByID[head.EntityID] = head
	}

	currentByID := make(map[string]syncItemStateDTO, len(items))
	mutations := make([]syncMutation, 0)

	var baseline []syncItemStateDTO

	for _, item := range items {
		currentByID[item.ID] = item

		head, hasHead := headByID[item.ID]
		if !hasHead {
			if !itemChangedAt(item).After(since) {
				if len(baseline) < maxSyncReconciliationEvents {
					baseline = append(baseline, item)
				}

				continue
			}

			if len(mutations) >= maxSyncReconciliationEvents {
				continue
			}

			mutations = append(mutations, itemRefetchMutation(workspaceID, item))

			continue
		}

		if head.Version > item.Version {
			return nil, nil, nil, nil, live.ErrInvalidJournalEvent
		}

		if (head.ScopeRevoked || !itemMatchesHead(item, head)) &&
			len(mutations) < maxSyncReconciliationEvents {
			mutations = append(mutations, itemRefetchMutation(workspaceID, item))
		}
	}

	return mutations, baseline, headByID, currentByID, nil
}

func (j *SyncJournal) insertItemHeadBaseline(
	ctx context.Context,
	ownerID, workspaceID string,
	item syncItemStateDTO,
) error {
	head := syncItemHeadDTO{
		OwnerID: ownerID, WorkspaceID: workspaceID,
		Entity: "item", EntityID: item.ID, Version: item.Version,
		UpdatedAt: item.UpdatedAt, ArchivedAt: item.ArchivedAt,
	}
	_, err := j.heads.UpdateOne(
		ctx,
		syncItemHeadFilter(ownerID, workspaceID, item.ID),
		bson.M{"$setOnInsert": head},
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}

func itemRefetchMutation(workspaceID string, item syncItemStateDTO) syncMutation {
	return syncMutation{
		workspaceID: workspaceID, entity: "item", entityID: item.ID,
		version: item.Version, operation: "refetch",
	}
}

func missingWorkspaceItems(
	heads []syncItemHeadDTO,
	currentByID map[string]syncItemStateDTO,
) []string {
	var missing []string

	for _, head := range heads {
		if head.ScopeRevoked {
			continue
		}

		if _, exists := currentByID[head.EntityID]; !exists {
			missing = append(missing, head.EntityID)
		}
	}

	return missing
}

func (j *SyncJournal) appendReconciliationEvents(
	ctx context.Context,
	ownerID string,
	mutations []syncMutation,
) ([]string, error) {
	events := make([]live.JournalEvent, len(mutations))

	reconciled := make([]string, len(mutations))
	for index, mutation := range mutations {
		events[index] = live.NewJournalEvent(
			ownerID, mutation.workspaceID, mutation.entity, mutation.entityID,
			mutation.version, mutation.operation, mutation.clientMutationID,
		)
		if err := events[index].ValidateMutation(); err != nil {
			return nil, err
		}

		reconciled[index] = mutation.entityID
	}

	_, err := j.appendEventsInTransaction(ctx, events)
	if err != nil {
		return nil, err
	}

	return reconciled, nil
}

func (j *SyncJournal) currentItemVersions(
	ctx context.Context,
	ownerID string,
	itemIDs []string,
) (map[string]uint64, error) {
	versions := make(map[string]uint64, len(itemIDs))
	if len(itemIDs) == 0 {
		return versions, nil
	}

	cursor, err := j.items.Find(
		ctx,
		bson.M{"owner_id": ownerID, "id": bson.M{"$in": itemIDs}},
		options.Find().SetProjection(bson.M{"id": 1, "version": 1}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var items []syncItemStateDTO
	if err := cursor.All(ctx, &items); err != nil {
		return nil, mapError(err)
	}

	for _, item := range items {
		versions[item.ID] = item.Version
	}

	return versions, nil
}

func syncItemHeadFilter(ownerID, workspaceID, itemID string) bson.M {
	return bson.M{
		"owner_id": ownerID, "workspace_id": workspaceID,
		"entity": "item", "entity_id": itemID,
	}
}

func itemChangedAt(item syncItemStateDTO) time.Time {
	changedAt := time.Time{}
	for _, candidate := range []*time.Time{item.CreatedAt, item.UpdatedAt, item.ArchivedAt} {
		if candidate != nil && candidate.After(changedAt) {
			changedAt = *candidate
		}
	}

	return changedAt
}

func itemMatchesHead(item syncItemStateDTO, head syncItemHeadDTO) bool {
	return item.Version == head.Version &&
		equalOptionalTime(item.UpdatedAt, head.UpdatedAt) &&
		equalOptionalTime(item.ArchivedAt, head.ArchivedAt)
}

func equalOptionalTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	return left.Equal(*right)
}

// ReadAfter returns the ordered events strictly after seq and the current
// sequence head. It rejects an expired cursor instead of returning an
// incomplete replay that could leave the replica silently divergent.
func (j *SyncJournal) ReadAfter(
	ctx context.Context,
	ownerID, workspaceID string,
	seq uint64,
	limit int64,
) ([]live.JournalEvent, uint64, error) {
	if ownerID == "" || workspaceID == "" || limit < 1 || limit > 500 {
		return nil, 0, live.ErrInvalidJournalEvent
	}

	var counter syncCounterDTO

	err := j.counters.FindOne(ctx, bson.M{
		"owner_id": ownerID, "workspace_id": workspaceID,
	}).Decode(&counter)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, err
	}

	head := counter.Seq
	if seq > head {
		return nil, head, live.ErrInvalidJournalEvent
	}

	retainedSince := time.Now().UTC().Add(-syncJournalRetention)
	retainedScope := bson.M{
		"owner_id": ownerID, "workspace_id": workspaceID,
		"occurred_at": bson.M{"$gte": retainedSince},
	}

	var oldest journalEventDTO

	err = j.events.FindOne(
		ctx,
		retainedScope,
		options.FindOne().SetSort(bson.D{{Key: "seq", Value: 1}}),
	).Decode(&oldest)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, head, err
	}

	if err == nil && seq < oldest.Seq-1 {
		return nil, head, live.ErrSyncCursorExpired
	}

	cursor, err := j.events.Find(
		ctx,
		bson.M{"$and": []bson.M{
			retainedScope,
			{"seq": bson.M{"$gt": seq, "$lte": head}},
		}},
		options.Find().SetSort(bson.D{{Key: "seq", Value: 1}}).SetLimit(limit),
	)
	if err != nil {
		return nil, head, err
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []journalEventDTO
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, head, err
	}

	events := make([]live.JournalEvent, 0, len(documents))
	for _, document := range documents {
		events = append(events, document.event())
	}

	if events == nil {
		events = []live.JournalEvent{}
	}

	expected := seq + 1
	for _, event := range events {
		if event.Seq != expected {
			return nil, head, live.ErrSyncCursorExpired
		}

		expected++
	}

	if expected <= head && int64(len(events)) < limit {
		return nil, head, live.ErrSyncCursorExpired
	}

	return events, head, nil
}

// Cursor returns the current sequence for a workspace without reading retained
// events. Snapshot creation uses it immediately before reading canonical data.
func (j *SyncJournal) Cursor(ctx context.Context, ownerID, workspaceID string) (uint64, error) {
	if ownerID == "" || workspaceID == "" {
		return 0, live.ErrInvalidJournalEvent
	}

	var counter syncCounterDTO

	err := j.counters.FindOne(ctx, bson.M{
		"owner_id": ownerID, "workspace_id": workspaceID,
	}).Decode(&counter)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}

	return counter.Seq, nil
}
