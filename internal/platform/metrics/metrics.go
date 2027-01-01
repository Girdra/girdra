// Package metrics keeps the optional counters of the application and serves
// them in the Prometheus text format on a separate internal port.
//
// Labels only hold values known at build time (route templates, job kinds,
// statuses): never an identifier, an address, a title or a raw path.
package metrics

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/platform/config"
)

const (
	// routeUnmatched groups the requests that match no route: their path is free text.
	routeUnmatched = "unmatched"
	methodOther    = "OTHER"

	queueTimeout = 2 * time.Second
)

// latencyBuckets are the upper bounds, in seconds, of the latency histogram.
var latencyBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// QueueReader counts the unfinished entries of each queue, by queue then by status.
type QueueReader interface {
	QueueDepths(ctx context.Context) (map[string]map[string]int64, error)
}

type requestKey struct{ route, method, status string }

type routeKey struct{ route, method string }

type jobKey struct{ kind, outcome string }

type histogram struct {
	buckets []uint64 // one per latencyBuckets entry, not cumulative
	count   uint64
	sum     float64
}

// Registry holds the metrics of one process. New returns nil when metrics are
// disabled: callers then install nothing at all.
type Registry struct {
	port    string
	version string
	started time.Time

	mu       sync.Mutex
	requests map[requestKey]uint64
	latency  map[routeKey]*histogram
	jobs     map[jobKey]uint64
	webhooks map[string]uint64

	// Set once, before the server starts.
	queues QueueReader
	live   map[string]func() int
}

// New returns the registry, or nil unless METRICS_ENABLED is true.
func New(cfg config.Config) *Registry {
	if !cfg.MetricsEnabled {
		return nil
	}

	return &Registry{
		port:     cfg.MetricsPort,
		version:  cfg.Version,
		started:  time.Now(),
		requests: map[requestKey]uint64{},
		latency:  map[routeKey]*histogram{},
		jobs:     map[jobKey]uint64{},
		webhooks: map[string]uint64{},
		live:     map[string]func() int{},
	}
}

// WithQueues sets the source of the queue depths, read at each scrape.
func (r *Registry) WithQueues(reader QueueReader) { r.queues = reader }

// WithLiveConnections adds a kind of live stream whose open connections are counted at each scrape.
func (r *Registry) WithLiveConnections(stream string, count func() int) { r.live[stream] = count }

// ExpectJobs starts the counters of the known jobs at zero: without it, the
// first attempt of a rare job would not show as an increase.
func (r *Registry) ExpectJobs(kinds []string, outcomes ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, kind := range kinds {
		for _, outcome := range outcomes {
			r.jobs[jobKey{kind, outcome}] += 0
		}
	}
}

// ExpectWebhooks starts the webhook counters at zero, for the same reason.
func (r *Registry) ExpectWebhooks(outcomes ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, outcome := range outcomes {
		r.webhooks[outcome] += 0
	}
}

// ObserveJob counts one attempt of a background job.
func (r *Registry) ObserveJob(kind, outcome string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.jobs[jobKey{kind, outcome}]++
}

// ObserveWebhook counts one attempt to process a received webhook.
func (r *Registry) ObserveWebhook(outcome string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.webhooks[outcome]++
}

// HTTP counts the requests and their latency by route template.
func (r *Registry) HTTP() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()

		c.Next()

		route := c.FullPath()
		if route == "" {
			route = routeUnmatched
		}

		// A live stream lasts as long as its client: its duration is not a latency.
		stream := c.Request.Method == http.MethodGet &&
			strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream")

		r.observeRequest(route, methodLabel(c.Request.Method), c.Writer.Status(), time.Since(started), stream)
	}
}

func (r *Registry) observeRequest(route, method string, status int, elapsed time.Duration, stream bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.requests[requestKey{route, method, statusClass(status)}]++

	if stream {
		return
	}

	key := routeKey{route, method}

	values := r.latency[key]
	if values == nil {
		values = &histogram{buckets: make([]uint64, len(latencyBuckets))}
		r.latency[key] = values
	}

	seconds := elapsed.Seconds()
	values.count++
	values.sum += seconds

	for i, bound := range latencyBuckets {
		if seconds <= bound {
			values.buckets[i]++

			break
		}
	}
}

// methodLabel bounds the label: a client may send any word as a method.
func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return methodOther
	}
}

func statusClass(status int) string {
	if status < 100 || status > 599 {
		return "unknown"
	}

	return strconv.Itoa(status/100) + "xx"
}
