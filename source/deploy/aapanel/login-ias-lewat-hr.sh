#!/usr/bin/env bash
# Menyalakan atau membatalkan login IAS lewat HR di server humanix (HR dan IAS satu server). Jalankan sebagai kotakcantik:
#   ~/login-ias-lewat-hr.sh          nyalakan (aman diulang)
#   ~/login-ias-lewat-hr.sh batal    kembalikan login IAS seperti sebelumnya
set -euo pipefail
HR=${HR:-https://hr.erayadigital.co.id}
IAS=${IAS:-https://ias.erayadigital.co.id}
D=${D:-$HOME/humanix-deploy}
HR_ENV=$D/api.env
IAS_ENV=${IAS_ENV:-/www/wwwroot/ias/api/.env}
LAMA=$D/ias-sso-lama.env   # nilai SSO_* IAS sebelum diubah; dipakai saat batal
TS=$(date +%F-%H%M%S)
umask 077

berhenti() { echo "STOP: $*" >&2; exit 1; }
# Nilai lewat stdin tee: tidak tampil di layar maupun daftar proses.
isi() { sudo sed -i "/^$2=/d" "$1"; printf '%s=%s\n' "$2" "$3" | sudo tee -a "$1" >/dev/null; }
nilai() { sudo sed -n "s/^$2=//p" "$1" | tail -1; }
rapikan() { sudo sed -i -e '$a\' "$1"; }   # pastikan baris terakhir diakhiri baris baru
tunggu() { for _ in $(seq 1 30); do curl -fsS -m 5 "$1" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }
db_ias() { docker exec siak_postgres psql -U siak -d siak -Atc "$1"; }
kode() { curl -s -o /dev/null -m 15 -w '%{http_code}' "$1" || true; }

batalkan() {
  if [ -f "$LAMA" ]; then
    echo "==> IAS: kembalikan pengaturan login lama"
    rapikan "$IAS_ENV"; sudo sed -i '/^SSO_/d' "$IAS_ENV"; sudo cat "$LAMA" | sudo tee -a "$IAS_ENV" >/dev/null
    sudo systemctl restart siak-api
    tunggu http://127.0.0.1:8083/readyz || berhenti "siak-api tidak sehat. Cek: sudo journalctl -u siak-api -n 50"
  else
    echo "    IAS belum pernah diubah, dilewati"
  fi
  echo "==> HR: matikan server login untuk IAS"
  rapikan "$HR_ENV"; isi "$HR_ENV" OIDC_SIGNING_KEY ""
  sudo systemctl restart humanix-api humanix-worker
  tunggu http://127.0.0.1:8084/readyz || berhenti "humanix-api tidak sehat. Cek: sudo journalctl -u humanix-api -n 50"
  rm -f "$LAMA"
}

sudo -v
[ -f "$HR_ENV" ] || berhenti "$HR_ENV tidak ada"
sudo test -f "$IAS_ENV" || berhenti "$IAS_ENV tidak ada"

case ${1:-nyala} in
  batal) batalkan; echo "SELESAI: login IAS kembali seperti sebelumnya."; exit 0 ;;
  nyala) ;;
  *) berhenti "pakai: $0 [batal]" ;;
esac

echo "==> 1/4 periksa akun IAS"
[ "$(db_ias "SELECT to_regproc('keeps_local_password') IS NOT NULL")" = t ] || berhenti "IAS belum versi terbaru; jalankan ~/update-ias.sh dulu"
terkunci=$(db_ias "SELECT count(*) FROM accounts WHERE status='active' AND keeps_local_password(id) AND password_hash IS NULL")
[ "$terkunci" = 0 ] || berhenti "$terkunci owner/pengelola IAS belum punya sandi IAS. Buat dulu di IAS > Keamanan, supaya tidak terkunci bila HR mati"
anggota=$(db_ias "SELECT count(*) FROM accounts WHERE status='active' AND NOT keeps_local_password(id) AND password_hash IS NOT NULL")
if [ "$anggota" != 0 ]; then
  echo "    $anggota anggota IAS punya sandi lokal. Sandi itu DIHAPUS PERMANEN saat mereka pertama masuk lewat HR."
  read -rp "    Ketik HAPUS untuk lanjut: " jawab; [ "$jawab" = HAPUS ] || berhenti "dibatalkan, belum ada yang diubah"
fi
echo "    aman: tidak ada owner yang akan terkunci"

echo "==> 2/4 backup"
mkdir -p "$D/backups"
docker exec siak_postgres pg_dump -U siak -Fc siak > "$D/backups/ias-sebelum-sso-$TS.dump"
docker exec humanix_pg pg_dump -U eraya_hr -Fc eraya_hr > "$D/backups/hr-sebelum-sso-$TS.dump"
cp "$HR_ENV" "$HR_ENV.bak-$TS"
sudo cp -p "$IAS_ENV" "$IAS_ENV.bak-$TS"
if [ "$(nilai "$IAS_ENV" SSO_PROVIDER)" != hr ]; then sudo grep '^SSO_' "$IAS_ENV" > "$LAMA" || true; fi

echo "==> 3/4 HR"
rahasia=$(nilai "$HR_ENV" IAS_SSO_CLIENT_SECRET); [ -n "$rahasia" ] || rahasia=$(openssl rand -hex 32)
kunci=$(nilai "$HR_ENV" OIDC_SIGNING_KEY)
[ -n "$kunci" ] || kunci=$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2>/dev/null | openssl base64 -A)
rapikan "$HR_ENV"
isi "$HR_ENV" IAS_WEB_URL "$IAS"
isi "$HR_ENV" IAS_SSO_CLIENT_SECRET "$rahasia"
isi "$HR_ENV" OIDC_SIGNING_KEY "$kunci"
sudo systemctl restart humanix-api humanix-worker
# Dibuka lewat alamat publik, sama seperti yang nanti dilakukan server IAS.
if ! tunggu http://127.0.0.1:8084/readyz || [ "$(kode "$HR/api/oidc/.well-known/openid-configuration")" != 200 ]; then
  echo "    GAGAL: server login HR tidak menjawab; dikembalikan"; batalkan; exit 1
fi
echo "    server login HR aktif"

echo "==> 4/4 IAS"
rapikan "$IAS_ENV"
isi "$IAS_ENV" SSO_PROVIDER hr
isi "$IAS_ENV" SSO_ISSUER "$HR/api/oidc"
isi "$IAS_ENV" SSO_CLIENT_ID ias
isi "$IAS_ENV" SSO_CLIENT_SECRET "$rahasia"
isi "$IAS_ENV" SSO_REDIRECT_URI "$IAS/auth/eraya/callback"
sudo systemctl restart siak-api
sehat=ya; tunggu http://127.0.0.1:8083/readyz || sehat=tidak
tujuan=$(curl -s -o /dev/null -m 20 -w '%{redirect_url}' "$IAS/auth/eraya/start") || true
case $sehat$tujuan in
  "ya$HR/sso/authorize?"*) echo "    tombol login IAS sudah mengarah ke HR" ;;
  *) echo "    GAGAL: IAS tidak mengarah ke HR; dikembalikan"; batalkan; exit 1 ;;
esac

echo
echo "SELESAI. Coba: buka $IAS/login > Masuk lewat Eraya HR."
ias=$(docker exec humanix_pg psql -U eraya_hr -d eraya_hr -Atc "SELECT count(*) FROM company_members WHERE 'ias' = ANY(apps)")
[ "$ias" != 0 ] || echo "PENTING: belum ada akun HR yang diberi akses IAS. HR > Anggota > centang IAS dulu, kalau tidak login ditolak."
echo "Membatalkan: ~/login-ias-lewat-hr.sh batal"
