package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type itemTemplateDocument struct {
	ID                  string                       `bson:"id"`
	OwnerID             string                       `bson:"owner_id"`
	WorkspaceID         string                       `bson:"workspace_id"`
	Name                string                       `bson:"name"`
	ItemType            string                       `bson:"item_type"`
	Description         string                       `bson:"description"`
	Body                string                       `bson:"body"`
	DefaultStatus       string                       `bson:"default_status"`
	Fields              []templateFieldDefinitionDTO `bson:"fields"`
	Relations           []productivity.ResourceRef   `bson:"relations"`
	RecurrenceFrequency string                       `bson:"recurrence_frequency,omitempty"`
	RecurrenceInterval  int                          `bson:"recurrence_interval,omitempty"`
	Checklists          []checklistDTO               `bson:"checklists,omitempty"`
	Version             uint64                       `bson:"version"`
	ArchivedAt          *time.Time                   `bson:"archived_at,omitempty"`
	Provenance          string                       `bson:"provenance"`
	CreatedAt           time.Time                    `bson:"created_at"`
	UpdatedAt           time.Time                    `bson:"updated_at"`
}
type taskTypeDocument struct {
	ID              string     `bson:"id"`
	OwnerID         string     `bson:"owner_id"`
	WorkspaceID     string     `bson:"workspace_id"`
	Name            string     `bson:"name"`
	SingularName    string     `bson:"singular_name,omitempty"`
	PluralName      string     `bson:"plural_name,omitempty"`
	Icon            string     `bson:"icon,omitempty"`
	Description     string     `bson:"description,omitempty"`
	Order           int        `bson:"order"`
	Color           string     `bson:"color"`
	Statuses        []string   `bson:"statuses,omitempty"`
	Fields          []string   `bson:"fields,omitempty"`
	DefaultForLists bool       `bson:"default_for_lists,omitempty"`
	Active          bool       `bson:"active"`
	Version         uint64     `bson:"version"`
	Provenance      string     `bson:"provenance,omitempty"`
	ArchivedAt      *time.Time `bson:"archived_at,omitempty"`
	CreatedAt       time.Time  `bson:"created_at"`
	UpdatedAt       time.Time  `bson:"updated_at"`
}

func itemTemplateToDocument(v productivity.ItemTemplate) itemTemplateDocument {
	return itemTemplateDocument{
		v.ID,
		v.OwnerID,
		v.WorkspaceID,
		v.Name,
		v.ItemType,
		v.Description,
		v.Body,
		v.DefaultStatus,
		templateFieldsToDocuments(v.Fields),
		v.Relations,
		v.RecurrenceFrequency,
		v.RecurrenceInterval,
		convertBSONModel[[]productivity.Checklist, []checklistDTO](v.Checklists),
		v.Version,
		v.ArchivedAt,
		v.Provenance,
		v.CreatedAt.UTC(),
		v.UpdatedAt.UTC(),
	}
}

func itemTemplateFromDocument(v itemTemplateDocument) productivity.ItemTemplate {
	return productivity.ItemTemplate{
		ID:                  v.ID,
		OwnerID:             v.OwnerID,
		WorkspaceID:         v.WorkspaceID,
		Name:                v.Name,
		ItemType:            v.ItemType,
		Description:         v.Description,
		Body:                v.Body,
		DefaultStatus:       v.DefaultStatus,
		Fields:              templateFieldsFromDocuments(v.Fields),
		Relations:           v.Relations,
		RecurrenceFrequency: v.RecurrenceFrequency,
		RecurrenceInterval:  v.RecurrenceInterval,
		Checklists:          convertBSONModel[[]checklistDTO, []productivity.Checklist](v.Checklists),
		Version:             v.Version,
		Archive:             domain.Archive{ArchivedAt: v.ArchivedAt},
		Provenance:          v.Provenance,
		CreatedAt:           v.CreatedAt.UTC(),
		UpdatedAt:           v.UpdatedAt.UTC(),
	}
}

func taskTypeToDocument(v productivity.TaskType) taskTypeDocument {
	return taskTypeDocument{
		ID:              v.ID,
		OwnerID:         v.OwnerID,
		WorkspaceID:     v.WorkspaceID,
		Name:            v.Name,
		SingularName:    v.SingularName,
		PluralName:      v.PluralName,
		Icon:            v.Icon,
		Description:     v.Description,
		Order:           v.Order,
		Color:           v.Color,
		Statuses:        v.Statuses,
		Fields:          v.Fields,
		DefaultForLists: v.DefaultForLists,
		Active:          v.Active,
		Version:         v.Version,
		Provenance:      v.Provenance,
		ArchivedAt:      v.ArchivedAt,
		CreatedAt:       v.CreatedAt.UTC(),
		UpdatedAt:       v.UpdatedAt.UTC(),
	}
}

func taskTypeFromDocument(v taskTypeDocument) productivity.TaskType {
	return productivity.TaskType{
		ID:              v.ID,
		OwnerID:         v.OwnerID,
		WorkspaceID:     v.WorkspaceID,
		Name:            v.Name,
		SingularName:    v.SingularName,
		PluralName:      v.PluralName,
		Icon:            v.Icon,
		Description:     v.Description,
		Order:           v.Order,
		Color:           v.Color,
		Statuses:        v.Statuses,
		Fields:          v.Fields,
		DefaultForLists: v.DefaultForLists,
		Active:          v.Active,
		Version:         v.Version,
		Provenance:      v.Provenance,
		Archive:         domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:       v.CreatedAt.UTC(),
		UpdatedAt:       v.UpdatedAt.UTC(),
	}
}

func (r *ProductivityRepository) CreateItemTemplate(ctx context.Context, v productivity.ItemTemplate) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.WorkspaceID,
		"item_template",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.itemTemplates.InsertOne(transactionCtx, itemTemplateToDocument(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetItemTemplate(
	ctx context.Context,
	owner, id string,
) (productivity.ItemTemplate, error) {
	var d itemTemplateDocument

	e := r.itemTemplates.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if e != nil {
		return productivity.ItemTemplate{}, mapError(e)
	}

	return itemTemplateFromDocument(d), nil
}

func (r *ProductivityRepository) ListItemTemplates(
	ctx context.Context,
	owner, workspace string,
	archived *bool,
) ([]productivity.ItemTemplate, error) {
	f := bson.M{"owner_id": owner, "workspace_id": workspace}

	return listProductivityConfiguration(ctx, r.itemTemplates, f, archived,
		bson.D{{Key: "name", Value: 1}, {Key: "id", Value: 1}}, itemTemplateFromDocument)
}

func (r *ProductivityRepository) UpdateItemTemplate(ctx context.Context, v productivity.ItemTemplate) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.WorkspaceID,
		"item_template",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			res, replaceErr := r.itemTemplates.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				itemTemplateToDocument(v),
			)
			if replaceErr != nil {
				return mapError(replaceErr)
			}

			if res.MatchedCount == 0 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}

func (r *ProductivityRepository) CreateTaskType(ctx context.Context, v productivity.TaskType) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.WorkspaceID,
		"task_type",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.taskTypes.InsertOne(transactionCtx, taskTypeToDocument(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetTaskType(ctx context.Context, owner, id string) (productivity.TaskType, error) {
	var d taskTypeDocument

	e := r.taskTypes.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if e != nil {
		return productivity.TaskType{}, mapError(e)
	}

	return taskTypeFromDocument(d), nil
}

func (r *ProductivityRepository) ListTaskTypes(
	ctx context.Context,
	owner, workspace string,
	archived *bool,
) ([]productivity.TaskType, error) {
	f := bson.M{"owner_id": owner, "workspace_id": workspace}

	return listProductivityConfiguration(ctx, r.taskTypes, f, archived,
		bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}, taskTypeFromDocument)
}

func listProductivityConfiguration[D any, V any](
	ctx context.Context, collection *mongo.Collection, filter bson.M, archived *bool,
	sort bson.D, convert func(D) V,
) ([]V, error) {
	if archived != nil {
		filter["archived_at"] = nil
		if *archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		}
	}

	cursor, err := collection.Find(ctx, filter, options.Find().SetSort(sort))
	if err != nil {
		return nil, err
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []D
	if err = cursor.All(ctx, &documents); err != nil {
		return nil, err
	}

	result := make([]V, len(documents))
	for i := range documents {
		result[i] = convert(documents[i])
	}

	return result, nil
}

func (r *ProductivityRepository) UpdateTaskType(ctx context.Context, v productivity.TaskType) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.WorkspaceID,
		"task_type",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			res, replaceErr := r.taskTypes.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				taskTypeToDocument(v),
			)
			if replaceErr != nil {
				return mapError(replaceErr)
			}

			if res.MatchedCount == 0 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}

var _ productivity.ProductivityConfigurationRepository = (*ProductivityRepository)(nil)
