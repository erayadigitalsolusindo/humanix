#!/usr/bin/env bash
# Update production: ambil kode -> build -> backup -> ganti wadah (API migrasi otomatis) -> tunggu sehat.
set -euo pipefail
cd "$(dirname "$0")"
git pull --ff-only
echo "==> kode sekarang:"; git log --oneline -1
docker compose build
docker compose exec -T backup sh /backup.sh sekali
docker compose up -d --wait --wait-timeout 180
docker compose ps
