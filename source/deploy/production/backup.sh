#!/bin/sh
# Dump database tiap BACKUP_EVERY_HOURS jam ke /backups; bila BACKUP_REMOTE diisi (mis. offsite:hr-backup), disalin ke luar
# server lewat rclone. Sekali jalan saja: backup.sh sekali
keep="${BACKUP_KEEP_DAYS:-14}"
gagal() { echo "GAGAL: $1"; [ -n "$ALERT_WEBHOOK_URL" ] && wget -qO- --header 'Content-Type: application/json' --post-data "{\"text\":\"Eraya HR backup GAGAL: $1\"}" "$ALERT_WEBHOOK_URL" >/dev/null 2>&1; return 1; }
umask 077

satu_kali() {
  f="/backups/hr-$(date +%Y%m%d-%H%M%S).dump"
  if ! pg_dump -h postgres -U eraya_hr -Fc -f "$f.tmp" eraya_hr; then rm -f "$f.tmp"; gagal pg_dump; return 1; fi
  mv "$f.tmp" "$f"; echo "backup ok $f"
  if [ -n "$BACKUP_REMOTE" ]; then
    command -v rclone >/dev/null || apk add --no-cache rclone >/dev/null || { gagal "rclone tidak bisa dipasang"; return 1; }
    rclone copy "$f" "$BACKUP_REMOTE" || { gagal "salin ke $BACKUP_REMOTE"; return 1; }
    echo "salin ok $BACKUP_REMOTE"
  fi
  # Hanya dijalankan setelah backup baru berhasil, jadi kegagalan beruntun tidak menghabiskan backup lama.
  find /backups -maxdepth 1 -name 'hr-*.dump' -mtime +"$keep" -delete
}

[ "$1" = sekali ] && { satu_kali; exit; }
while true; do satu_kali; sleep $(( ${BACKUP_EVERY_HOURS:-6} * 3600 )); done
