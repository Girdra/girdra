package mongo

import (
	"context"
	"fmt"
	"math"
	"os"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type benchmarkSourceResolver struct {
	inner interface {
		productivity.SourceResolver
		productivity.BatchSourceResolver
	}
	calls atomic.Int64
}

func (r *benchmarkSourceResolver) ResolveSource(
	ctx context.Context, owner string, ref productivity.ResourceRef,
) (productivity.ResolvedSource, error) {
	r.calls.Add(1)

	return r.inner.ResolveSource(ctx, owner, ref)
}

func (r *benchmarkSourceResolver) ResolveSources(
	ctx context.Context, owner string, refs []productivity.ResourceRef,
) ([]productivity.ResolvedSource, error) {
	r.calls.Add(int64(len(refs)))

	return r.inner.ResolveSources(ctx, owner, refs)
}

type mongoReadMetrics struct {
	commands atomic.Int64
	request  atomic.Int64
	response atomic.Int64
}

var benchmarkRunCounter atomic.Int64

func (m *mongoReadMetrics) reset() {
	m.commands.Store(0)
	m.request.Store(0)
	m.response.Store(0)
}

func percentile(samples []time.Duration, p float64) time.Duration {
	if len(samples) == 0 {
		return 0
	}

	values := append([]time.Duration(nil), samples...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	index := int(math.Ceil(p*float64(len(values)))) - 1

	return values[index]
}

func percentileInt64(samples []int64, p float64) int64 {
	if len(samples) == 0 {
		return 0
	}

	values := append([]int64(nil), samples...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	index := int(math.Ceil(p*float64(len(values)))) - 1

	return values[index]
}

// Run explicitly with -bench; it always creates and drops a uniquely named
// database on the local disposable mongod at 127.0.0.1:27022.
//
//nolint:gocognit // The local benchmark keeps fixture sizes and their per-operation metrics together.
func BenchmarkMongoProductivityReads(b *testing.B) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	metrics := &mongoReadMetrics{}
	monitor := &event.CommandMonitor{
		Started: func(_ context.Context, e *event.CommandStartedEvent) {
			if e.DatabaseName == "admin" {
				return
			}

			metrics.commands.Add(1)
			metrics.request.Add(int64(len(e.Command)))
		},
		Succeeded: func(_ context.Context, e *event.CommandSucceededEvent) {
			if e.DatabaseName != "admin" {
				metrics.response.Add(int64(len(e.Reply)))
			}
		},
	}

	client, err := mongo.Connect(options.Client().
		ApplyURI("mongodb://127.0.0.1:27022").
		SetMonitor(monitor))
	if err != nil {
		b.Fatalf("connect to disposable local MongoDB: %v", err)
	}

	defer func() { _ = client.Disconnect(context.Background()) }()

	if err := client.Ping(ctx, nil); err != nil {
		b.Fatalf("ping disposable local MongoDB at 127.0.0.1:27022: %v", err)
	}

	dbName := fmt.Sprintf("girdra_read_bench_%d_%d", os.Getpid(), time.Now().UnixNano())

	db := &Database{Client: client, DB: &safeDatabase{Database: client.Database(dbName)}}
	if err := db.DB.Drop(ctx); err != nil {
		b.Fatalf("clear stale isolated benchmark database: %v", err)
	}

	defer func() { _ = db.DB.Drop(context.Background()) }()

	if err := db.ensureIndexes(ctx); err != nil {
		b.Fatalf("create indexes in isolated benchmark database: %v", err)
	}

	repository := NewProductivityRepository(db)

	for _, perList := range []int{100, 1_000, 25_000} {
		b.Run(fmt.Sprintf("items_per_list=%d/lists=5", perList), func(b *testing.B) {
			const listCount = 5

			runID := benchmarkRunCounter.Add(1)
			dashboardID := fmt.Sprintf("dashboard-%d-%d", perList, runID)
			owner := fmt.Sprintf("read-benchmark-owner-%d-%d", perList, runID)

			targetListID := fmt.Sprintf("targets-%d-%d", perList, runID)
			if err := repository.CreateOrganizationList(ctx, productivity.OrganizationList{
				ID: targetListID, OwnerID: owner, Name: targetListID, Domain: "tasks",
				Visibility: productivity.VisibilityPrivate, Version: 1,
			}); err != nil {
				b.Fatalf("create resolver target list: %v", err)
			}

			targets := make([]any, 0, perList*listCount/3)

			listIDs := make([]string, listCount)
			for listIndex := range listIDs {
				listID := fmt.Sprintf("list-%d-%d-%d", perList, runID, listIndex)

				listIDs[listIndex] = listID
				if err := repository.CreateOrganizationList(ctx, productivity.OrganizationList{
					ID: listID, OwnerID: owner, Name: listID, Domain: "tasks",
					Visibility: productivity.VisibilityPrivate, Version: 1,
				}); err != nil {
					b.Fatalf("create fixture list %s: %v", listID, err)
				}

				fixtures := make([]any, 0, perList)
				for itemIndex := range perList {
					id := fmt.Sprintf("%s-item-%06d", listID, itemIndex)

					doc := organizationItemDTO{
						ID: id, OwnerID: owner, ListID: listID, Type: "task",
						Title: id, Order: itemIndex, Status: "todo", Version: 1,
					}
					if itemIndex%4 == 0 {
						targetID := id + "-source"
						doc.Resource = convertBSONModel[*productivity.ResourceRef, *resourceRefDTO](
							&productivity.ResourceRef{Domain: "item", ID: targetID},
						)
						targets = append(targets, organizationItemDTO{
							ID: targetID, OwnerID: owner, ListID: targetListID, Type: "task",
							Title: targetID, Order: len(targets), Status: "todo", Version: 1,
						})
					}

					if itemIndex%8 == 0 {
						targetID := id + "-relation"
						doc.Fields = convertBSONModel[
							map[string]productivity.CustomValue,
							map[string]customValueDTO,
						](map[string]productivity.CustomValue{
							"related": {Relation: &productivity.RelationValue{Domain: "item", ID: targetID}},
						})
						targets = append(targets, organizationItemDTO{
							ID: targetID, OwnerID: owner, ListID: targetListID, Type: "task",
							Title: targetID, Order: len(targets), Status: "todo", Version: 1,
						})
					}

					fixtures = append(fixtures, doc)
				}

				if len(fixtures) > 0 {
					if _, err := db.DB.Collection("organization_items").InsertMany(ctx, fixtures); err != nil {
						b.Fatalf("seed list %s: %v", listID, err)
					}
				}
			}

			if len(targets) > 0 {
				if _, err := db.DB.Collection("organization_items").InsertMany(ctx, targets); err != nil {
					b.Fatalf("seed resolver source items: %v", err)
				}
			}

			dashboard := productivity.Dashboard{
				ID: dashboardID, OwnerID: owner, Name: "Benchmark",
				ListIDs: listIDs,
				Widgets: []productivity.DashboardWidget{{ID: "count", Title: "Count", Kind: productivity.WidgetCount}},
				Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}
			if _, err := db.DB.Collection("productivity_dashboards").
				InsertOne(ctx, dashboardToDTO(dashboard)); err != nil {
				b.Fatalf("create dashboard fixture (database %s, id %s): %v", dbName, dashboardID, err)
			}

			resolver := &benchmarkSourceResolver{inner: &ProductivitySourceResolver{db: db}}
			dashboardService := productivity.NewService(repository, repository, nil, resolver)
			listService := productivity.NewOrganizationService(repository, nil, resolver)
			samples := make([]time.Duration, b.N)

			var commandCount, requestBytes, responseBytes, sourceCalls int64

			commandSamples, requestSamples, responseSamples := make(
				[]int64,
				b.N,
			), make(
				[]int64,
				b.N,
			), make(
				[]int64,
				b.N,
			)
			b.ResetTimer()

			for i := range b.N {
				metrics.reset()
				resolver.calls.Store(0)

				started := time.Now()

				if _, err := dashboardService.BuildDashboardReadModel(ctx, owner, dashboardID); err != nil {
					b.Fatalf("BuildDashboardReadModel: %v", err)
				}

				samples[i] = time.Since(started)
				commandCount += metrics.commands.Load()
				requestBytes += metrics.request.Load()
				responseBytes += metrics.response.Load()
				sourceCalls += resolver.calls.Load()
				commandSamples[i] = metrics.commands.Load()
				requestSamples[i] = metrics.request.Load()
				responseSamples[i] = metrics.response.Load()
			}

			b.StopTimer()
			b.ReportMetric(float64(percentile(samples, .50).Microseconds()), "p50-us")
			b.ReportMetric(float64(percentile(samples, .95).Microseconds()), "p95-us")
			b.ReportMetric(float64(commandCount)/float64(b.N), "commands/op")
			b.ReportMetric(float64(requestBytes)/float64(b.N), "request-B/op")
			b.ReportMetric(float64(responseBytes)/float64(b.N), "reply-B/op")
			b.ReportMetric(float64(sourceCalls)/float64(b.N), "resolve/op")
			b.ReportMetric(float64(percentileInt64(commandSamples, .50)), "commands-p50/op")
			b.ReportMetric(float64(percentileInt64(commandSamples, .95)), "commands-p95/op")
			b.ReportMetric(float64(percentileInt64(requestSamples, .50)), "request-p50-B/op")
			b.ReportMetric(float64(percentileInt64(requestSamples, .95)), "request-p95-B/op")
			b.ReportMetric(float64(percentileInt64(responseSamples, .50)), "reply-p50-B/op")
			b.ReportMetric(float64(percentileInt64(responseSamples, .95)), "reply-p95-B/op")

			listSamples := make([]time.Duration, b.N)
			listCommands, listRequests, listReplies, listSources := int64(0), int64(0), int64(0), int64(0)

			listCommandSamples, listRequestSamples, listReplySamples := make(
				[]int64,
				b.N,
			), make(
				[]int64,
				b.N,
			), make(
				[]int64,
				b.N,
			)
			for i := range b.N {
				metrics.reset()
				resolver.calls.Store(0)

				started := time.Now()

				items, err := listService.ListItems(ctx, owner, listIDs[0], productivity.OrganizationFilter{})
				if err != nil || len(items) != perList {
					b.Fatalf("ListItems returned %d items, err=%v", len(items), err)
				}

				listSamples[i] = time.Since(started)
				listCommands += metrics.commands.Load()
				listRequests += metrics.request.Load()
				listReplies += metrics.response.Load()
				listSources += resolver.calls.Load()
				listCommandSamples[i] = metrics.commands.Load()
				listRequestSamples[i] = metrics.request.Load()
				listReplySamples[i] = metrics.response.Load()
			}

			b.ReportMetric(float64(perList), "list-items/op")
			b.ReportMetric(float64(perList*listCount), "dashboard-items/op")
			b.ReportMetric(float64(percentile(listSamples, .50).Microseconds()), "list-p50-us")
			b.ReportMetric(float64(percentile(listSamples, .95).Microseconds()), "list-p95-us")
			b.ReportMetric(float64(listCommands)/float64(b.N), "list-commands/op")
			b.ReportMetric(float64(listRequests)/float64(b.N), "list-request-B/op")
			b.ReportMetric(float64(listReplies)/float64(b.N), "list-reply-B/op")
			b.ReportMetric(float64(listSources)/float64(b.N), "list-resolve/op")
			b.ReportMetric(float64(percentileInt64(listCommandSamples, .50)), "list-commands-p50/op")
			b.ReportMetric(float64(percentileInt64(listCommandSamples, .95)), "list-commands-p95/op")
			b.ReportMetric(float64(percentileInt64(listRequestSamples, .50)), "list-request-p50-B/op")
			b.ReportMetric(float64(percentileInt64(listRequestSamples, .95)), "list-request-p95-B/op")
			b.ReportMetric(float64(percentileInt64(listReplySamples, .50)), "list-reply-p50-B/op")
			b.ReportMetric(float64(percentileInt64(listReplySamples, .95)), "list-reply-p95-B/op")
		})
	}
}
