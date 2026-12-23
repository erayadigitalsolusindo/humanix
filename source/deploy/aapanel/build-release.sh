#!/usr/bin/env bash
# Build rilis DI SERVER: ~/hr-src -> ~/hr-release.tar.gz (API, worker, bootstrap, web). Alat build sama dengan IAS.
set -euo pipefail
export PATH=/opt/node26/bin:/usr/local/go/bin:$HOME/.bun/bin:$PATH
SRC=${SRC:-$HOME/hr-src/source}
RELEASE=${RELEASE:-$HOME/hr-release.tar.gz}
OUT=$(mktemp -d); trap 'rm -rf "$OUT"' EXIT

[ "$(uname -m)" = x86_64 ] || { echo "GAGAL: server bukan x86_64"; exit 1; }
echo "==> alat"; go version; bun --version

echo "==> 1/3 build API, worker, bootstrap (migrasi ikut di dalam API)"
for c in api worker bootstrap; do
  ( cd "$SRC/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o "$OUT/hr-$c" "./cmd/$c" )
done

echo "==> 2/3 build web"
( cd "$SRC/web" && bun install --frozen-lockfile && VITE_API_BASE_URL='' bun run build )
mkdir -p "$OUT/web" && cp -r "$SRC/web/build/." "$OUT/web/"
cp "$SRC/deploy/aapanel/apache-web-rewrite.conf" "$OUT/web/.htaccess"

echo "==> 3/3 cek isi dan kemas"
for f in hr-api hr-worker hr-bootstrap web/200.html web/.htaccess; do [ -e "$OUT/$f" ] || { echo "GAGAL: $f tidak ada"; exit 1; }; done
tar -czf "$RELEASE" -C "$OUT" .
ls -lh "$RELEASE"; echo "SELESAI"
