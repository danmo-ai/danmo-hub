#!/usr/bin/env bash
# Install danmo-hub from an extracted Linux release package.
# Run as root on the target host (Ubuntu/Debian/RHEL-like with systemd).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
BIN_SRC="${ROOT}/bin/danmo-hub"
UNIT_SRC="${ROOT}/systemd/danmo-hub.service"
ENV_SRC="${ROOT}/env/danmo-hub.env"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "error: run as root (sudo $0)" >&2
  exit 1
fi
if [[ ! -x "$BIN_SRC" ]]; then
  echo "error: missing binary at $BIN_SRC" >&2
  exit 1
fi
if ! command -v systemctl >/dev/null 2>&1; then
  echo "error: systemd (systemctl) is required" >&2
  exit 1
fi

id -u danmo-hub >/dev/null 2>&1 || useradd --system --home /var/lib/danmo-hub --shell /usr/sbin/nologin danmo-hub

install -d -m 0755 /usr/local/bin /etc/danmo-hub /var/lib/danmo-hub
install -m 0755 "$BIN_SRC" /usr/local/bin/danmo-hub
install -m 0644 "$UNIT_SRC" /etc/systemd/system/danmo-hub.service

if [[ ! -f /etc/danmo-hub/danmo-hub.env ]]; then
  install -m 0640 "$ENV_SRC" /etc/danmo-hub/danmo-hub.env
  chown root:danmo-hub /etc/danmo-hub/danmo-hub.env
else
  echo "keeping existing /etc/danmo-hub/danmo-hub.env"
fi

install -d -m 0750 -o danmo-hub -g danmo-hub /var/lib/danmo-hub /var/lib/danmo-hub/acme-cache
chown -R danmo-hub:danmo-hub /var/lib/danmo-hub

systemctl daemon-reload
systemctl enable danmo-hub.service
systemctl restart danmo-hub.service

echo
echo "danmo-hub installed."
echo "  binary : /usr/local/bin/danmo-hub ($(/usr/local/bin/danmo-hub -version))"
echo "  config : /etc/danmo-hub/danmo-hub.env"
echo "  unit   : danmo-hub.service"
echo
echo "DNS: point your ACME_DOMAIN A/AAAA to this host (default hub.danmo.work)."
echo "Ports: open TCP 80 (ACME) and 443 (HTTPS/WSS)."
echo "TLS: Let's Encrypt cert is issued/renewed automatically by the process."
echo "Custom domain: edit /etc/danmo-hub/danmo-hub.env (ACME_DOMAIN / ACME_EMAIL), then restart."
echo
systemctl --no-pager --full status danmo-hub.service || true
