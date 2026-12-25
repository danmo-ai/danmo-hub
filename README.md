# danmo-hub

TLS reverse-tunnel hub for Danmo Work: PC connectors dial out over WSS; mobile/API clients reach the PC local API through HTTPS.

The native iPhone client lives in [danmo-work](https://github.com/danmo-ai/danmo-work) under `ios/`. `scripts/fakeconnector` is the test connector used by that client's contract script.

See [proto/tunnel/v1.md](proto/tunnel/v1.md) for the wire protocol (same as `danmo-work/docs/remote/tunnel-v1.md`).

## Run (dev plaintext)

```bash
HUB_DEV_HTTP=1 HUB_ADDR=:8443 HUB_DB=./hub.db go run ./cmd/hub
```

## Run (TLS cert files)

```bash
TLS_CERT_FILE=./cert.pem TLS_KEY_FILE=./key.pem HUB_ADDR=:8443 go run ./cmd/hub
```

## Run (Let's Encrypt)

Free certs are issued and **renewed automatically** by the Hub process
(`autocert` ACME HTTP-01 on `:80`) — no certbot cron.

Official default domain is **hub.danmo.work**. For your own domain, set
`ACME_DOMAIN` (see [Custom domain](#custom-domain)).

```bash
ACME_DOMAIN=hub.danmo.work ACME_EMAIL=ops@danmo.work \
  ACME_CACHE_DIR=./acme-cache HUB_ADDR=:443 go run ./cmd/hub
```

DNS `A`/`AAAA` must point at the host; open TCP **80** and **443**.

## Custom domain

Self-host with any domain you control (e.g. `hub.example.com`):

1. **DNS** — create `A` (and optional `AAAA`) for your hostname → server public IP. Wait until it resolves.
2. **Firewall / security group** — allow inbound TCP **80** (ACME HTTP-01) and **443** (HTTPS / WSS). Nothing else should bind those ports (no nginx/caddy in front unless it terminates TLS itself — then use `TLS_CERT_FILE` / `TLS_KEY_FILE` instead of ACME).
3. **Install** the Linux package, then edit env **before** or after first start:

```bash
sudo nano /etc/danmo-hub/danmo-hub.env
```

```bash
HUB_ADDR=:443
HUB_DB=/var/lib/danmo-hub/hub.db

# Your hostname (required for autocert)
ACME_DOMAIN=hub.example.com
# Contact email for Let's Encrypt expiry notices
ACME_EMAIL=you@example.com
ACME_CACHE_DIR=/var/lib/danmo-hub/acme-cache
```

4. Restart and verify:

```bash
sudo systemctl restart danmo-hub
sudo journalctl -u danmo-hub -f
curl -fsS https://hub.example.com/healthz
```

Notes:

- Cert is issued on the **first HTTPS request** to that hostname; cache lives under `ACME_CACHE_DIR` and renews in-process.
- `ACME_DOMAIN` may be a comma-separated list (e.g. `hub.example.com,www.hub.example.com`) if you need aliases on the same cert.
- Changing `ACME_DOMAIN` later: update DNS + env, clear or keep the old cache dir (new name gets a new cert), then restart.
- `install.sh` **keeps** an existing `/etc/danmo-hub/danmo-hub.env` on upgrade — your custom domain is preserved.
- PC connector and phone should use `wss://` / `https://` with the **same** hostname.

## Linux release package

GitHub Actions builds `linux/amd64` + `linux/arm64` tarballs on tag `v*` (or
manual `workflow_dispatch`). Each package includes the binary, systemd unit,
env preset, and `install.sh`.

```bash
# local pack
make pack-linux

# on server
tar -xzf danmo-hub-v*-linux-amd64.tar.gz
cd danmo-hub-v*-linux-amd64
sudo ./install.sh
# then edit /etc/danmo-hub/danmo-hub.env for your ACME_DOMAIN / ACME_EMAIL
sudo systemctl restart danmo-hub
```

Artifacts: [GitHub Releases](https://github.com/danmo-ai/danmo-hub/releases).

## Pairing

1. PC connects to `/v1/connector` and registers `device_id` + `device_secret`.
2. PC (or curl) `POST /v1/pair/code` with device credentials → short code.
3. Mobile `POST /v1/pair/exchange` with `{ "code": "…" }` → bearer token.
4. `Authorization: Bearer <token>` on `/api/v1/*` is reverse-proxied to the PC.

Offline PC ⇒ `503 {"error":"device_offline"}`.

## Mobile web (built-in)

Hub serves a phone-friendly Vue client at `/` (same origin as the APIs), built with **dq-ui** (`@danqing/dq-ui` / tokens / shell). Works in Android Chrome and iOS Safari — no App Store install. Supports **Add to Home Screen** (PWA manifest + service worker).

1. On the PC: Settings → Danmo Hub → generate a pairing code.
2. On the phone browser: open `https://<hub-host>/` (or `http://…` in `HUB_DEV_HTTP=1`).
3. Enter the pairing code → Hub stores a device-scoped token in `localStorage`.
4. Pick a **project**, then a **session** → browse turns, send messages, approve / answer prompts.

SSE also accepts `?access_token=` for clients that cannot set `Authorization` (e.g. `EventSource`).

### Rebuild the web UI

Requires sibling checkout `../dq-ui` (built). Then:

```bash
make web          # npm install + vite build → web/static (go:embed)
HUB_DEV_HTTP=1 HUB_ADDR=:8443 go run ./cmd/hub
```

Dev (hot reload, proxies Hub on `:8443`):

```bash
cd web/frontend && npm run dev
```
