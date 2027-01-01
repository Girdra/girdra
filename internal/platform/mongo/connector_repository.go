package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ConnectorRepository struct {
	collection *mongo.Collection
}

func NewConnectorRepository(db *Database) *ConnectorRepository {
	return &ConnectorRepository{collection: db.DB.Collection("connectors")}
}

type connectorDocument struct {
	ID         string            `bson:"id"`
	OwnerID    string            `bson:"owner_id"`
	Workspace  string            `bson:"workspace_id,omitempty"`
	Type       string            `bson:"type"`
	Provider   string            `bson:"provider"`
	Scope      connector.Scope   `bson:"scope"`
	Status     connector.Status  `bson:"status"`
	Config     map[string]string `bson:"config"`
	Secrets    map[string]string `bson:"secrets,omitempty"`
	Version    uint64            `bson:"version"`
	ArchivedAt *time.Time        `bson:"archived_at,omitempty"`
	CreatedAt  time.Time         `bson:"created_at"`
	UpdatedAt  time.Time         `bson:"updated_at"`
}

func connectorDocumentFromDomain(value connector.Connector) connectorDocument {
	return connectorDocument{
		ID:         value.ID,
		OwnerID:    value.OwnerID,
		Workspace:  value.Workspace,
		Type:       value.Type,
		Provider:   value.Provider,
		Scope:      value.Scope,
		Status:     value.Status,
		Config:     cloneStringMap(value.Config),
		Secrets:    cloneStringMap(value.Secrets),
		Version:    value.Version,
		ArchivedAt: value.ArchivedAt,
		CreatedAt:  value.CreatedAt.UTC(),
		UpdatedAt:  value.UpdatedAt.UTC(),
	}
}

func (d connectorDocument) domain() connector.Connector {
	return connector.Connector{
		ID:        d.ID,
		OwnerID:   d.OwnerID,
		Workspace: d.Workspace,
		Type:      d.Type,
		Provider:  d.Provider,
		Scope:     d.Scope,
		Status:    d.Status,
		Config:    cloneStringMap(d.Config),
		Secrets:   cloneStringMap(d.Secrets),
		Version:   d.Version,
		Archive:   domain.Archive{ArchivedAt: cloneTime(d.ArchivedAt)},
		CreatedAt: d.CreatedAt.UTC(),
		UpdatedAt: d.UpdatedAt.UTC(),
	}
}

func (r *ConnectorRepository) Get(
	ctx context.Context,
	owner, id string,
) (connector.Connector, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document connectorDocument
	if err := r.collection.FindOne(ctx, bson.M{
		"owner_id": owner,
		"id":       id,
	}).Decode(&document); err != nil {
		return connector.Connector{}, mapError(err)
	}

	return document.domain(), nil
}

func (r *ConnectorRepository) List(
	ctx context.Context,
	owner, workspace string,
	archived bool,
) ([]connector.Connector, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := bson.M{"owner_id": owner}
	if workspace != "" {
		filter["$or"] = bson.A{
			bson.M{"workspace_id": workspace},
			bson.M{"workspace_id": bson.M{"$exists": false}},
		}
	}

	if archived {
		filter["archived_at"] = bson.M{"$ne": nil}
	} else {
		filter["archived_at"] = nil
	}

	cursor, err := r.collection.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []connectorDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]connector.Connector, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *ConnectorRepository) FindByConfig(
	ctx context.Context,
	connectorType, key, value string,
) ([]connector.Connector, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"type":          connectorType,
		"config." + key: value,
		"archived_at":   nil,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []connectorDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]connector.Connector, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *ConnectorRepository) Create(
	ctx context.Context,
	value connector.Connector,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, connectorDocumentFromDomain(value))

	return mapError(err)
}

func (r *ConnectorRepository) Save(
	ctx context.Context,
	value connector.Connector,
	expected uint64,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{
			"owner_id": ownerID(value),
			"id":       value.ID,
			"version":  expected,
		},
		connectorDocumentFromDomain(value),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func ownerID(value connector.Connector) string {
	return value.OwnerID
}

func cloneStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(value))
	for key, item := range value {
		result[key] = item
	}

	return result
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}

	result := value.UTC()

	return &result
}

var _ connector.Repository = (*ConnectorRepository)(nil)
