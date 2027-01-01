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

const syncEventStreamRetryDelay = time.Second

type syncEventPublisher interface {
	Publish(live.JournalEvent) error
}

type syncEventChange struct {
	OperationType string                `bson:"operationType"`
	FullDocument  syncEventFullDocument `bson:"fullDocument"`
}

type syncEventFullDocument struct {
	Event journalEventDTO `bson:",inline"`
}

// SyncEventStreamer relays committed journal inserts to the process-local
// wakeup hub. The journal itself remains the only source of event data.
type SyncEventStreamer struct {
	collection *mongo.Collection
	publisher  syncEventPublisher
}

func NewSyncEventStreamer(db *Database, publisher syncEventPublisher) *SyncEventStreamer {
	return &SyncEventStreamer{
		collection: db.DB.Collection("sync_events"),
		publisher:  publisher,
	}
}

// Run watches the journal collection, resuming from its last token after
// transient failures. Replayed notifications are harmless because consumers
// always catch up from their own durable sequence cursor.
func (s *SyncEventStreamer) Run(ctx context.Context) error {
	var token bson.Raw
	for ctx.Err() == nil {
		stream, err := s.open(ctx, token)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			if isResumeFailure(err) {
				token = nil
			}

			if !waitSyncEventStreamRetry(ctx) {
				return nil
			}

			continue
		}

		token, err = s.consume(ctx, stream, token)

		_ = stream.Close(ctx)
		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			if isResumeFailure(err) {
				token = nil
			}
		}

		if !waitSyncEventStreamRetry(ctx) {
			return nil
		}
	}

	return nil
}

func (s *SyncEventStreamer) open(ctx context.Context, token bson.Raw) (*mongo.ChangeStream, error) {
	opts := options.ChangeStream().SetFullDocument(options.Default)
	if len(token) != 0 {
		opts.SetResumeAfter(token)
	}

	return s.collection.Watch(ctx, syncEventStreamPipeline(), opts)
}

func syncEventStreamPipeline() mongo.Pipeline {
	return mongo.Pipeline{bson.D{{Key: "$match", Value: bson.M{
		"operationType": "insert",
		"ns.coll":       "sync_events",
	}}}}
}

func (s *SyncEventStreamer) consume(
	ctx context.Context,
	stream *mongo.ChangeStream,
	token bson.Raw,
) (bson.Raw, error) {
	for stream.Next(ctx) {
		var change syncEventChange
		if err := stream.Decode(&change); err != nil {
			return token, fmt.Errorf("decode sync journal change: %w", err)
		}

		event := change.FullDocument.Event.event()
		if err := event.Validate(); err != nil {
			return token, err
		}

		if err := s.publisher.Publish(event); err != nil && !errors.Is(err, live.ErrWakeupHubClosed) {
			return token, fmt.Errorf("publish sync journal wakeup: %w", err)
		}

		token = stream.ResumeToken()
	}

	return token, stream.Err()
}

func waitSyncEventStreamRetry(ctx context.Context) bool {
	timer := time.NewTimer(syncEventStreamRetryDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
