package mongo

import (
	"context"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/mailqueue"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Ready reports whether the database answers before the deadline of ctx.
func (d *Database) Ready(ctx context.Context) error { return d.Client.Ping(ctx, nil) }

// queueStatuses lists the unfinished statuses of each queue. Finished entries
// are left out: they accumulate, and counting them would get slower over time.
var queueStatuses = []struct {
	name, collection string
	statuses         []string
}{
	{"jobs", "jobs", []string{
		string(job.StatusQueued), string(job.StatusSending), string(job.StatusFailed), string(job.StatusDeadLetter),
	}},
	{"mail", "mail_queue", []string{
		mailqueue.StatusQueued, mailqueue.StatusSending, mailqueue.StatusFailed, mailqueue.StatusDeadLetter,
	}},
	{"github_webhooks", "github_webhook_events", []string{
		string(github.WebhookPending), string(github.WebhookProcessing), string(github.WebhookFailed),
	}},
}

// QueueDepths counts the unfinished entries by queue then by status. Every
// status is present, with zero when nothing waits. The status indexes cover it.
func (d *Database) QueueDepths(ctx context.Context) (map[string]map[string]int64, error) {
	depths := make(map[string]map[string]int64, len(queueStatuses))

	for _, queue := range queueStatuses {
		cursor, err := d.DB.Collection(queue.collection).Aggregate(ctx, bson.A{
			bson.M{"$match": bson.M{"status": bson.M{"$in": queue.statuses}}},
			bson.M{"$group": bson.M{"_id": "$status", "count": bson.M{"$sum": 1}}},
		})
		if err != nil {
			return nil, mapError(err)
		}

		var groups []struct {
			Status string `bson:"_id"`
			Count  int64  `bson:"count"`
		}
		if err := cursor.All(ctx, &groups); err != nil {
			return nil, mapError(err)
		}

		counts := make(map[string]int64, len(queue.statuses))
		for _, status := range queue.statuses {
			counts[status] = 0
		}

		for _, group := range groups {
			counts[group.Status] = group.Count
		}

		depths[queue.name] = counts
	}

	return depths, nil
}
