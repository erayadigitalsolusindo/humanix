#!/usr/bin/env bash
# Satu perintah update staging: ambil kode -> build -> backup -> pasang -> restart -> cek kesehatan.
# Jalankan sebagai user biasa (sudo diminta di tahap pemasangan). BRANCH=nama-cabang ~/update-hr.sh untuk menguji cabang lain.
set -euo pipefail
cd "$HOME/hr-src"
git fetch origin "${BRANCH:-main}"
git checkout --detach FETCH_HEAD
echo "==> kode sekarang:"; git log --oneline -1
"$HOME/build-release-hr.sh"
sudo bash /www/wwwroot/hr/deploy/aapanel/update.sh "$HOME/hr-release.tar.gz"
