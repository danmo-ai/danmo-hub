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

```bash
ACME_DOMAIN=hub.example.com ACME_EMAIL=ops@example.com HUB_ADDR=:443 go run ./cmd/hub
```

## Pairing

1. PC connects to `/v1/connector` and registers `device_id` + `device_secret`.
2. PC (or curl) `POST /v1/pair/code` with device credentials → short code.
3. Mobile `POST /v1/pair/exchange` with `{ "code": "…" }` → bearer token.
4. `Authorization: Bearer <token>` on `/api/v1/*` is reverse-proxied to the PC.

Offline PC ⇒ `503 {"error":"device_offline"}`.
