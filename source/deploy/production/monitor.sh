#!/bin/sh
# Cek /readyz tiap 30 dtk; peringatan hanya saat status berubah (2 kegagalan berturut-turut = turun).
state=up; fails=0
notify() { echo "$1"; [ -n "$ALERT_WEBHOOK_URL" ] && wget -qO- --post-data "{\"text\":\"$1\"}" --header 'Content-Type: application/json' "$ALERT_WEBHOOK_URL" >/dev/null 2>&1; true; }
while true; do
  if wget -qO- -T 5 http://api:8084/readyz >/dev/null 2>&1; then
    fails=0; [ "$state" = down ] && { state=up; notify "Eraya HR: /readyz pulih"; }
  else
    fails=$((fails+1)); [ "$fails" -ge 2 ] && [ "$state" = up ] && { state=down; notify "Eraya HR: /readyz GAGAL"; }
  fi
  sleep 30
done
