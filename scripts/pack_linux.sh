#!/usr/bin/env bash
# Build a Linux release tarball with binary + systemd/ACME install layout.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
VERSION="${VERSION#v}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo unknown)}"
DATE="${DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

OUT_DIR="${OUT_DIR:-${ROOT}/dist}"
NAME="danmo-hub-v${VERSION}-${GOOS}-${GOARCH}"
STAGE="${OUT_DIR}/${NAME}"

rm -rf "$STAGE"
mkdir -p "$STAGE/bin" "$STAGE/systemd" "$STAGE/env"

LDFLAGS="-s -w"
LDFLAGS+=" -X github.com/danmo-ai/danmo-hub/internal/version.Version=${VERSION}"
LDFLAGS+=" -X github.com/danmo-ai/danmo-hub/internal/version.Commit=${COMMIT}"
LDFLAGS+=" -X github.com/danmo-ai/danmo-hub/internal/version.Date=${DATE}"

echo "building ${NAME} ..."
CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "$LDFLAGS" -o "$STAGE/bin/danmo-hub" ./cmd/hub

cp deploy/danmo-hub.service "$STAGE/systemd/"
cp deploy/danmo-hub.env "$STAGE/env/"
cp deploy/install.sh "$STAGE/"
chmod +x "$STAGE/bin/danmo-hub" "$STAGE/install.sh"

cat >"$STAGE/README.md" <<EOF
# Danmo Hub ${VERSION} (${GOOS}/${GOARCH})

Production package with free Let's Encrypt TLS (auto issue + renew via
in-process ACME; no certbot). Default env uses \`hub.danmo.work\` — change
\`ACME_DOMAIN\` for your own hostname.

## Install

On the server (systemd, root):

\`\`\`bash
tar -xzf ${NAME}.tar.gz
cd ${NAME}
sudo ./install.sh
\`\`\`

## Custom domain

1. DNS \`A\`/\`AAAA\` for **your hostname** → this host
2. TCP **80** (ACME HTTP-01) and **443** (HTTPS / WSS) open
3. Edit \`/etc/danmo-hub/danmo-hub.env\`:

\`\`\`bash
ACME_DOMAIN=hub.example.com
ACME_EMAIL=you@example.com
\`\`\`

4. \`sudo systemctl restart danmo-hub\`
5. \`curl -fsS https://hub.example.com/healthz\`

\`install.sh\` keeps an existing env file on upgrade. Certificates live under
\`/var/lib/danmo-hub/acme-cache\` and renew automatically while the service runs.

## Ops

\`\`\`bash
sudo systemctl status danmo-hub
sudo journalctl -u danmo-hub -f
/usr/local/bin/danmo-hub -version
# replace with your ACME_DOMAIN:
curl -fsS https://hub.danmo.work/healthz
\`\`\`
EOF

mkdir -p "$OUT_DIR"
TAR="${OUT_DIR}/${NAME}.tar.gz"
tar -C "$OUT_DIR" -czf "$TAR" "$NAME"
(
  cd "$OUT_DIR"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$(basename "$TAR")" >"$(basename "$TAR").sha256"
  else
    shasum -a 256 "$(basename "$TAR")" >"$(basename "$TAR").sha256"
  fi
)

echo "wrote $TAR"
ls -lh "$TAR" "${TAR}.sha256"
if [[ "$GOOS" == "$(go env GOHOSTOS)" && "$GOARCH" == "$(go env GOHOSTARCH)" ]]; then
  "$STAGE/bin/danmo-hub" -version
else
  echo "cross-built ${GOOS}/${GOARCH}; skip local -version"
fi
