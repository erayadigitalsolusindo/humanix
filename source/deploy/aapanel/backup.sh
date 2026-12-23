#!/usr/bin/env bash
# Cron harian (aaPanel → Cron → Shell Script, mis. 02:45):  bash /www/wwwroot/hr/deploy/aapanel/backup.sh
set -euo pipefail
D=/www/wwwroot/hr/backups; mkdir -p "$D"; chmod 700 "$D"
f="$D/db-$(date +%F).dump"
docker exec hr_postgres pg_dump -U eraya_hr -Fc eraya_hr > "$f.tmp"
mv "$f.tmp" "$f"
find "$D" -name 'db-*.dump' -mtime +14 -delete
find "$D" -name 'pre-update-*.dump' -mtime +30 -delete
