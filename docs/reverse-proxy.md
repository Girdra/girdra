# Reverse proxy, HTTPS and local network access

Girdra listens on plain HTTP, port `8080` of the `web` container. A reverse proxy in front of it
provides HTTPS. Only the `web` container receives traffic: never publish the port of the `api`
container, which trusts the client address and scheme that `web` sends.

Girdra uses server-sent events for live updates and no WebSocket, so a proxy needs no upgrade rule.

## Settings

| Variable | Containers | Default | Effect |
| --- | --- | --- | --- |
| `TRUSTED_PROXIES` | `web` | empty | Comma-separated IP addresses and CIDR ranges of your proxies, for example `172.30.80.0/24,fd00:80::/64`. |
| `ALLOW_INSECURE_HTTP` | `web` and `api` | `false` | `true` accepts plain HTTP outside `localhost`. See [the limits](#plain-http-on-a-local-network). |

Invalid values stop the container with an explanation in its log.

### `TRUSTED_PROXIES`

When a connection comes from one of these addresses, Girdra reads:

- `X-Forwarded-For` for the client address, ignoring every trusted address from the right;
- `X-Forwarded-Proto` for the public scheme, a single `http` or `https` value.

From any other address, these headers are ignored, so a client cannot forge its address or the
scheme. `X-Forwarded-Host`, `Forwarded` and `X-Real-IP` are always ignored: the proxy must keep the
original `Host` header.

- Trust the network that only your proxy and Girdra share, not a whole private network. Every
  machine in the range can forge a client address.
- Do not publish the port of `web` while you trust its Docker network: Docker can make outside
  connections appear to come from the gateway of that network.
- Ranges wider than `/8` (IPv4) or `/7` (IPv6), such as `0.0.0.0/0` and `::/0`, are refused.
- With another proxy or CDN in front of yours, configure your proxy to accept the headers of that
  first hop only, and add its addresses to `TRUSTED_PROXIES`.

`TRAEFIK_TRUSTED_PROXY_CIDRS` is the former name. It still works when `TRUSTED_PROXIES` is empty and
writes a deprecation notice to the log.

## Network

The examples below expect this layout. The proxy reaches Girdra as `web`, and the fixed subnet gives
a stable value for `TRUSTED_PROXIES`. Write it in `compose.override.yaml`, next to `compose.yaml`, with
the image and files of your proxy. The [Caddy profile](install.md#https-with-caddy) needs none of this.

```yaml
services:
  web:
    ports: !reset [] # only the proxy reaches Girdra
    environment:
      TRUSTED_PROXIES: 172.30.80.0/24
    networks: [default, proxy]

  proxy:
    image: caddy:2.11.9-alpine # or the image named in the example you follow
    restart: unless-stopped
    ports: ["80:80", "443:443"]
    networks: [proxy]

networks:
  proxy:
    ipam:
      config:
        - subnet: 172.30.80.0/24
```

Replace `girdra.example.com` with your domain. These examples are started and checked by
`frontend/nginx-proxy.test.sh`: client address, scheme, live events and a 25 MiB upload.

### Caddy

Image `caddy:2.11.9-alpine`. Mount this file as `/etc/caddy/Caddyfile` and keep `/data` in a volume.
Caddy obtains the certificate and redirects HTTP to HTTPS by itself.

<!-- test: caddy /etc/caddy/Caddyfile -->
```caddyfile
girdra.example.com {
	reverse_proxy web:8080
}
```

### Traefik

Image `traefik:v3.8.3`. Mount the first file as `/etc/traefik/traefik.yml`, the second one as
`/etc/traefik/dynamic/girdra.yml`, and keep `/acme` in a volume.

<!-- test: traefik /etc/traefik/traefik.yml -->
```yaml
entryPoints:
  web:
    address: ":80"
    http:
      redirections:
        entryPoint:
          to: websecure
          scheme: https
  websecure:
    address: ":443"
providers:
  file:
    directory: /etc/traefik/dynamic
certificatesResolvers:
  letsencrypt:
    acme:
      email: admin@example.com
      storage: /acme/acme.json
      httpChallenge:
        entryPoint: web
```

<!-- test: traefik /etc/traefik/dynamic/girdra.yml -->
```yaml
http:
  routers:
    girdra:
      rule: Host(`girdra.example.com`)
      entryPoints: [websecure]
      service: girdra
      tls:
        certResolver: letsencrypt
  services:
    girdra:
      loadBalancer:
        servers:
          - url: http://web:8080
```

### Traefik on Docker Swarm

A Traefik that reads Swarm labels needs no file: [swarm.md](swarm.md) gives the labels and the stack.

### Nginx

Image `nginx:1.30.9-alpine`. Mount this file as `/etc/nginx/conf.d/girdra.conf` and your certificate
in `/etc/nginx/certs`.

<!-- test: nginx /etc/nginx/conf.d/girdra.conf -->
```nginx
server {
    listen 80;
    server_name girdra.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    server_name girdra.example.com;
    ssl_certificate /etc/nginx/certs/fullchain.pem;
    ssl_certificate_key /etc/nginx/certs/privkey.pem;

    # Attachments can weigh 25 MiB, plus the form around them.
    client_max_body_size 26m;

    location / {
        proxy_pass http://web:8080;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        # Live events: send each one at once and keep quiet connections open.
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
```

## Plain HTTP on a local network

By default, Girdra answers plain HTTP requests with a `403` page that explains what to do. Without
HTTPS, anyone on the network can read passwords, sessions and data. Two cases still work over HTTP:

- `localhost`, `*.localhost`, `127.0.0.0/8` and `[::1]`, which browsers treat as secure;
- the health probes `/healthz` and `/api/health`.

The best option on a local network is a proxy with a certificate, for example Caddy with
[`tls internal`](https://caddyserver.com/docs/caddyfile/directives/tls), or a domain validated through
DNS.

To accept plain HTTP on a network you trust, set `ALLOW_INSECURE_HTTP=true` on **both** the `web` and
`api` containers. Each one writes a warning at start-up. With it:

- cookies lose the `Secure` attribute for plain HTTP requests only. HTTPS requests keep it;
- passkeys, push notifications, offline mode and installation as an app stay unavailable over HTTP:
  browsers reserve them for HTTPS;
- sign in with an e-mail address and a password. Give the `http://` address, with its port, as the
  public address in the [setup screen](install.md#first-start): sign-in only works at that address;
- OIDC providers such as Google and the MCP server still require an HTTPS address in production;
- after you add HTTPS on the same host, on the standard port, sign-in works there too. Then
  [correct the public address](install.md#correct-the-public-address): Girdra uses it in the links it creates;
- use a host name for HTTP that never serves HTTPS: a browser does not let an HTTP page replace the
  `Secure` cookies of the same host, so signing in would fail.

## Troubleshooting

- **The "Girdra refuses plain HTTP" page appears on an `https://` address**: the proxy is missing from
  `TRUSTED_PROXIES`, or it does not send `X-Forwarded-Proto: https`. If another proxy handles HTTPS
  before yours, yours must be told to trust it, or it reports `http`.
- **Every session shows the address of the proxy**: same cause, for `X-Forwarded-For`.
- **Live updates arrive late**: disable response buffering in the proxy.
- **Large attachments fail with `413`**: raise the body limit of the proxy to at least 26 MB.
