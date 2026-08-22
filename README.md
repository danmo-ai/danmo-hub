# danmo-hub

TLS reverse-tunnel hub for Danmo Work: PC connectors dial out over WSS; mobile/API clients reach the PC local API through HTTPS.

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

Production domain defaults to **hub.danmo.work**. Free certs are issued and
**renewed automatically** by the Hub process (`autocert` ACME HTTP-01 on `:80`)
— no certbot cron.

```bash
ACME_DOMAIN=hub.danmo.work ACME_EMAIL=ops@danmo.work \
  ACME_CACHE_DIR=./acme-cache HUB_ADDR=:443 go run ./cmd/hub
```

DNS `A`/`AAAA` for `hub.danmo.work` must point at the host; open TCP **80** and **443**.

## Linux release package

GitHub Actions builds `linux/amd64` + `linux/arm64` tarballs on tag `v*` (or
manual `workflow_dispatch`). Each package includes the binary, systemd unit,
env preset for `hub.danmo.work`, and `install.sh`.

```bash
# local pack
make pack-linux

# on server
tar -xzf danmo-hub-v*-linux-amd64.tar.gz
cd danmo-hub-v*-linux-amd64
sudo ./install.sh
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
