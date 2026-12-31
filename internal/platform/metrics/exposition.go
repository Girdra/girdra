package metrics

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"runtime"
	runtimemetrics "runtime/metrics"
	"slices"
	"strconv"
	"strings"
)

const (
	contentType = "text/plain; version=0.0.4; charset=utf-8"

	typeCounter   = "counter"
	typeGauge     = "gauge"
	typeHistogram = "histogram"
)

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// page writes the Prometheus text format, version 0.0.4.
type page struct{ out bytes.Buffer }

func (p *page) family(name, kind, help string) {
	fmt.Fprintf(&p.out, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

// sample writes one line; labels are name and value pairs.
func (p *page) sample(name string, value float64, labels ...string) {
	p.out.WriteString(name)

	for i := 0; i+1 < len(labels); i += 2 {
		separator := ","
		if i == 0 {
			separator = "{"
		}

		p.out.WriteString(separator + labels[i] + `="` + labelEscaper.Replace(labels[i+1]) + `"`)
	}

	if len(labels) > 0 {
		p.out.WriteString("}")
	}

	p.out.WriteString(" " + strconv.FormatFloat(value, 'g', -1, 64) + "\n")
}

func (p *page) single(name, kind, help string, value float64) {
	p.family(name, kind, help)
	p.sample(name, value)
}

// Handler serves the metrics page.
func (r *Registry) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, request *http.Request) {
		content := &page{}

		r.writeHTTP(content)
		r.writeWork(content)
		r.writeQueues(request.Context(), content)
		r.writeLive(content)
		r.writeProcess(content)

		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(content.out.Bytes())
	})

	return mux
}

func (r *Registry) writeHTTP(p *page) {
	r.mu.Lock()
	defer r.mu.Unlock()

	const total = "girdra_http_requests_total"

	p.family(total, typeCounter, "HTTP requests by route template, method and status class.")

	for _, key := range slices.SortedFunc(maps.Keys(r.requests), func(a, b requestKey) int {
		return cmp.Or(cmp.Compare(a.route, b.route), cmp.Compare(a.method, b.method), cmp.Compare(a.status, b.status))
	}) {
		p.sample(total, float64(r.requests[key]), "route", key.route, "method", key.method, "status", key.status)
	}

	const duration = "girdra_http_request_duration_seconds"

	p.family(duration, typeHistogram, "HTTP latency by route template and method, live streams excluded.")

	for _, key := range slices.SortedFunc(maps.Keys(r.latency), func(a, b routeKey) int {
		return cmp.Or(cmp.Compare(a.route, b.route), cmp.Compare(a.method, b.method))
	}) {
		values := r.latency[key]
		cumulative := uint64(0)

		for i, bound := range latencyBuckets {
			cumulative += values.buckets[i]
			p.sample(duration+"_bucket", float64(cumulative),
				"route", key.route, "method", key.method, "le", strconv.FormatFloat(bound, 'g', -1, 64))
		}

		p.sample(duration+"_bucket", float64(values.count), "route", key.route, "method", key.method, "le", "+Inf")
		p.sample(duration+"_sum", values.sum, "route", key.route, "method", key.method)
		p.sample(duration+"_count", float64(values.count), "route", key.route, "method", key.method)
	}
}

func (r *Registry) writeWork(p *page) {
	r.mu.Lock()
	defer r.mu.Unlock()

	const jobs = "girdra_job_attempts_total"

	p.family(jobs, typeCounter, "Background job attempts by kind and outcome.")

	for _, key := range slices.SortedFunc(maps.Keys(r.jobs), func(a, b jobKey) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.outcome, b.outcome))
	}) {
		p.sample(jobs, float64(r.jobs[key]), "kind", key.kind, "outcome", key.outcome)
	}

	const webhooks = "girdra_webhook_attempts_total"

	p.family(webhooks, typeCounter, "Attempts to process a received GitHub webhook, by outcome.")

	for _, outcome := range slices.Sorted(maps.Keys(r.webhooks)) {
		p.sample(webhooks, float64(r.webhooks[outcome]), "outcome", outcome)
	}
}

// writeQueues leaves the depths out when the database does not answer: the
// other metrics stay available, and girdra_queue_read_success tells why.
func (r *Registry) writeQueues(ctx context.Context, p *page) {
	if r.queues == nil {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()

	depths, err := r.queues.QueueDepths(ctx)

	success := 1.0
	if err != nil {
		success = 0
	}

	p.single("girdra_queue_read_success", typeGauge, "1 when the queues could be read from the database.", success)

	if err != nil {
		return
	}

	const entries = "girdra_queue_entries"

	p.family(entries, typeGauge, "Unfinished queue entries by queue and status.")

	for _, queue := range slices.Sorted(maps.Keys(depths)) {
		for _, status := range slices.Sorted(maps.Keys(depths[queue])) {
			p.sample(entries, float64(depths[queue][status]), "queue", queue, "status", status)
		}
	}
}

func (r *Registry) writeLive(p *page) {
	const connections = "girdra_live_connections"

	p.family(connections, typeGauge, "Open live update connections by stream.")

	for _, stream := range slices.Sorted(maps.Keys(r.live)) {
		p.sample(connections, float64(r.live[stream]()), "stream", stream)
	}
}

func (r *Registry) writeProcess(p *page) {
	p.family("girdra_build_info", typeGauge, "Running version.")
	p.sample("girdra_build_info", 1, "version", r.version, "go_version", runtime.Version())

	p.single("process_start_time_seconds", typeGauge, "Start time, in seconds since the epoch.",
		float64(r.started.UnixMilli())/1000)

	if seconds, ok := processCPUSeconds(); ok {
		p.single("process_cpu_seconds_total", typeCounter, "User and system CPU time, in seconds.", seconds)
	}

	families := []struct{ source, name, kind, help string }{
		{"/sched/goroutines:goroutines", "go_goroutines", typeGauge, "Goroutines that currently exist."},
		{"/sched/gomaxprocs:threads", "go_sched_gomaxprocs_threads", typeGauge, "Current GOMAXPROCS setting."},
		{
			"/memory/classes/heap/objects:bytes", "go_memstats_heap_alloc_bytes", typeGauge,
			"Heap memory used by live and not yet collected objects.",
		},
		{"/memory/classes/total:bytes", "go_memstats_sys_bytes", typeGauge, "Memory obtained from the system."},
		{"/gc/heap/allocs:bytes", "go_memstats_alloc_bytes_total", typeCounter, "Total heap memory allocated."},
		{"/gc/cycles/total:gc-cycles", "go_gc_cycles_total", typeCounter, "Completed garbage collection cycles."},
	}

	samples := make([]runtimemetrics.Sample, len(families))
	for i, family := range families {
		samples[i].Name = family.source
	}

	runtimemetrics.Read(samples)

	for i, family := range families {
		// An unknown name has another kind: a later Go version may drop one.
		if samples[i].Value.Kind() == runtimemetrics.KindUint64 {
			p.single(family.name, family.kind, family.help, float64(samples[i].Value.Uint64()))
		}
	}
}
