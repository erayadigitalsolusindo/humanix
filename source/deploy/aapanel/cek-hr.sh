#!/usr/bin/env bash
# Cek kesehatan Eraya HR dalam satu layar:  DOMAIN=hr-staging.contoh.id ~/cek-hr.sh
DOMAIN=${DOMAIN:?isi DOMAIN, mis. DOMAIN=hr-staging.contoh.id}
ok(){ echo "  [OK]       $*"; }; bad(){ echo "  [MASALAH]  $*"; }
r=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://127.0.0.1:8084/readyz || true)
[ "$r" = 200 ] && ok "readyz 200" || bad "readyz $r"
for s in eraya-hr-api eraya-hr-worker; do systemctl is-active --quiet $s && ok "service $s aktif" || bad "service $s mati"; done
for u in "https://$DOMAIN/login" "https://$DOMAIN/healthz"; do
  c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$u" || true); [ "$c" = 200 ] && ok "$u $c" || bad "$u $c"
done
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$DOMAIN/api/oidc/.well-known/openid-configuration" || true)
case $c in 200) ok "login IAS lewat HR aktif";; 503) ok "login IAS lewat HR belum dinyalakan";; *) bad "server OIDC $c";; esac
# update-hr.sh tidak memasang header ini; tanpa header Chat menolak menyala.
h=$(curl -sI --max-time 10 "https://$DOMAIN/" | grep -i '^content-security-policy:' || true)
case $h in *connect-src*frame-ancestors*) ok "header CSP terpasang";; *) bad "header CSP belum lengkap: tempel ulang apache-site.conf / nginx-site.conf";; esac
for n in hr_postgres hr_redis; do
  s=$(sudo docker inspect -f '{{.State.Health.Status}}' $n 2>/dev/null || echo tidak-ada); [ "$s" = healthy ] && ok "$n $s" || bad "$n $s"
done
last=$(sudo sh -c 'ls -t /www/wwwroot/hr/backups/db-*.dump 2>/dev/null' | head -1)
if [ -z "$last" ]; then bad "belum ada backup harian"; else
  age=$(( ( $(date +%s) - $(sudo stat -c %Y "$last") ) / 3600 )); [ "$age" -le 30 ] && ok "backup $age jam lalu" || bad "backup $age jam lalu"; fi
p=$(df --output=pcent /www | tail -1 | tr -dc 0-9); [ "$p" -lt 85 ] && ok "disk ${p}%" || bad "disk ${p}%"
