#!/usr/bin/env bash
# Jalankan sebagai root:  bash update.sh /path/hr-release.tar.gz
# Urutan: backup DB -> ganti program -> ganti web -> restart API (migrasi otomatis) -> cek /readyz -> restart worker.
set -euo pipefail
BASE=/www/wwwroot/hr
RELEASE=${1:?pakai: update.sh /path/hr-release.tar.gz}
APP_USER=${APP_USER:-www}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
tar -xzf "$RELEASE" -C "$tmp"

echo "==> 1/4 backup database"
mkdir -p "$BASE/backups"; chmod 700 "$BASE/backups"
dump="$BASE/backups/pre-update-$(date +%F-%H%M%S).dump"
docker exec hr_postgres pg_dump -U eraya_hr -Fc eraya_hr > "$dump"

echo "==> 2/4 ganti program"
for p in hr-api hr-worker hr-bootstrap; do
  [ -f "$BASE/api/$p" ] && cp "$BASE/api/$p" "$BASE/api/$p.prev"
  install -m 755 -o "$APP_USER" -g "$APP_USER" "$tmp/$p" "$BASE/api/$p.new"
  mv "$BASE/api/$p.new" "$BASE/api/$p"
done

echo "==> 3/4 ganti web"
rsync -a --delete "$tmp/web/" "$BASE/web/"
chown -R "$APP_USER:$APP_USER" "$BASE/web"

if [ "${SKIP_RESTART:-}" = 1 ]; then echo "SELESAI (service belum dijalankan)"; exit 0; fi
echo "==> 4/4 restart API lalu worker"
systemctl restart eraya-hr-api
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8084/readyz >/dev/null 2>&1; then
    systemctl restart eraya-hr-worker
    echo "OK (readyz sehat)"; exit 0
  fi
  sleep 2
done
echo "GAGAL: /readyz tidak sehat dalam 60 dtk. Cek: journalctl -u eraya-hr-api -n 50. Backup: $dump"; exit 1
