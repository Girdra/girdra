# Update from the app

Girdra can tell the owner that a new release exists, and deploy it on request. It is off by default.
When it is on, the settings show the running version, the expected one and a **Deploy** button.

The API never deploys anything itself: a container has no access to Docker, and giving it one would hand the
host to anyone who breaks in. A small **agent** runs on the host instead. It asks the API whether a deployment
was requested and, if so, runs [`scripts/update.sh`](install.md#update): backup, new files, new images, wait for
the API to be healthy. It then reports the result, which the settings page shows.

```text
owner clicks Deploy ──▶ API stores the request ◀── agent polls every minute (token)
                                                        │ backup, pull, deploy, health check
                        settings show the outcome ◀── agent reports running / done / failed
```

## Set it up with one command

In the directory of `compose.yaml` (or of `stack.yaml`), with the scripts of the release next to it:

```sh
sudo scripts/setup-updates.sh --url https://girdra.example --systemd          # Compose
sudo scripts/setup-updates.sh --url https://girdra.example --systemd --swarm  # Swarm
```

It generates the token, turns the flag on in `.env`, writes `/etc/girdra-agent.env` (readable by root only), installs
the service and the timer below and starts the timer. It keeps the token of `.env` when run again and never prints
it. Then redeploy (`docker compose up -d`, or `docker stack deploy` as in [swarm.md](swarm.md)) so that the API reads
the flag. Without `--systemd`, it writes `agent.env` in the current directory and stops there.

The sections below do the same by hand.

## Turn it on

1. Generate a secret for the agent: `openssl rand -hex 32`.
2. Set it with the flag, then restart the API.

   | | Compose (`.env`) | Swarm (`swarm/.env`) |
   | --- | --- | --- |
   | Flag | `UPDATES_ENABLED=true` | `GIRDRA_UPDATES_ENABLED=true` |
   | Secret | `UPDATES_AGENT_TOKEN=…` | `GIRDRA_UPDATES_AGENT_TOKEN=…` |

3. Install the agent on the host, as below.

With the flag on, the API asks GitHub for the latest release each time the settings read the update status, so a new release shows
at once. If GitHub cannot be reached, the last release it answered stays. Off, nothing leaves the
server and the routes of the agent answer `401`.

## Install the agent

Get `scripts/update.sh`, `scripts/update-agent.sh` and the backup script of your installation into the
directory of `compose.yaml` (or `stack.yaml`), as described in [Update](install.md#update). Put the address and
the secret in a file that only root reads:

```sh
sudo install -m 600 /dev/null /etc/girdra-agent.env
sudo tee /etc/girdra-agent.env >/dev/null <<'ENV'
GIRDRA_AGENT_URL=https://girdra.example
GIRDRA_AGENT_TOKEN=the-secret-of-step-1
ENV
```

Then a service and a timer. Adapt `WorkingDirectory` to the installation and add `--swarm` to `ExecStart` for a
Swarm stack:

```ini
# /etc/systemd/system/girdra-update-agent.service
[Unit]
Description=Carry out the Girdra deployments requested from the app
Wants=network-online.target
After=network-online.target docker.service

[Service]
Type=oneshot
WorkingDirectory=/opt/girdra
EnvironmentFile=/etc/girdra-agent.env
ExecStart=/opt/girdra/scripts/update-agent.sh
TimeoutStartSec=30min
```

```ini
# /etc/systemd/system/girdra-update-agent.timer
[Unit]
Description=Ask Girdra whether a deployment is requested

[Timer]
OnBootSec=2min
OnUnitActiveSec=1min

[Install]
WantedBy=timers.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now girdra-update-agent.timer
```

A minute is the longest the owner waits between the click and the start. The settings show when the agent last
contacted the API; if it never did, check `journalctl -u girdra-update-agent`.

## What it does and does not do

- It deploys the latest **stable** release only. A new major version is refused until you run
  `scripts/update.sh --to VERSION` by hand after reading the release notes.
- A backup is taken before anything changes. When a step fails, the settings show the last lines of the
  error and the agent stops: going back is manual, see [Go back](install.md#go-back-to-the-previous-version).
- Only the owner sees the page and can request a deployment. The token only lets the agent read the pending
  request and report its progress; it cannot read any data.
- A request the agent never handles is forgotten after an hour, and the owner can ask again.
