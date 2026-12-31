# Observability

By default Girdra needs no extra service: it writes its logs to the standard error, as JSON when
`APP_ENV=production`, and answers two probes on its main port.

| Route     | Answers 200 when       | Use                                                              |
| --------- | ---------------------- | ---------------------------------------------------------------- |
| `/health` | the process runs       | Container healthcheck. It also returns the running version.      |
| `/ready`  | MongoDB answers in 2 s | Monitoring, or a load balancer. Otherwise 503, without the cause. |

Call `/ready` on the API service (`http://api:8080/ready`). The web server does not proxy it: there, `/ready`
is a page of the interface and always answers 200.

## Metrics

| Variable          | Default | Effect                                                               |
| ----------------- | ------- | -------------------------------------------------------------------- |
| `METRICS_ENABLED` | `false` | `true` serves `/metrics`, in the Prometheus text format.             |
| `METRICS_PORT`    | `9090`  | Port of `/metrics`. It must be free and differ from `APP_PORT`.      |

When metrics are off, no port is opened and nothing is measured. When they are on and the port cannot be
opened, the API stops at start-up with an error that names the port.

The metrics have no authentication. **Never publish their port**: it listens on every interface of the
container, for Prometheus only. The web server never routes it.

| Metric                                               | Labels                      |
| ---------------------------------------------------- | --------------------------- |
| `girdra_http_requests_total`                         | `route`, `method`, `status` |
| `girdra_http_request_duration_seconds` (histogram)   | `route`, `method`           |
| `girdra_queue_entries`                               | `queue`, `status`           |
| `girdra_queue_read_success`                          |                             |
| `girdra_job_attempts_total`                          | `kind`, `outcome`           |
| `girdra_webhook_attempts_total`                      | `outcome`                   |
| `girdra_live_connections`                            | `stream`                    |
| `girdra_build_info`                                  | `version`, `go_version`     |
| `go_*`, `process_*`                                  |                             |

- `route` is the template (`/api/v1/items/:id`), never the requested path. Requests that match no route share
  the value `unmatched`. `status` is a class such as `2xx`.
- No label holds an identifier, an e-mail address or a title. Keep it that way when you add a metric.
- Live streams count as requests once closed, and are left out of the latency.
- `girdra_queue_entries` is read from MongoDB at each scrape and covers unfinished entries only. When the
  database does not answer, it is missing and `girdra_queue_read_success` is 0.

## Prometheus and Grafana

`compose.observability.yaml` adds both, with a ready-made dashboard, on top of your Compose file:

```sh
export GRAFANA_ADMIN_PASSWORD='a password of your own'
docker compose -f compose.yaml -f compose.observability.yaml up -d
```

Then open <http://127.0.0.1:3000> and sign in as `admin`.

- The file expects services named `api`, `web` and `mongo`, with `api` on the default network of the project.
  It only changes `api`. Keep the `observability/` directory next to it.
- To use both files in every command, `scripts/restore.sh` included, write
  `COMPOSE_FILE=compose.yaml:compose.observability.yaml` and `GRAFANA_ADMIN_PASSWORD` in the `.env` file.
- Compose refuses to start without `GRAFANA_ADMIN_PASSWORD`. It is applied when the Grafana volume is created;
  change it later in Grafana.
- Only Grafana is published, on the loopback interface. `GRAFANA_PORT` changes its port. From another machine,
  use an SSH tunnel or a reverse proxy with HTTPS.
- Prometheus has no published port and keeps 15 days of data.
- To remove everything, run the same command with `rm -sf prometheus grafana`, delete the volumes
  `prometheus-data` and `grafana-data`, then start again without the second file.
