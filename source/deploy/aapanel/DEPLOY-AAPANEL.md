# Staging Eraya HR di aaPanel

Pola sama dengan IAS (`ias/source/deploy/aapanel/DEPLOY-AAPANEL.md`) dan bisa satu server dengannya. Production memakai [Docker](../production/README.md).

```
Browser ──► Apache/Nginx aaPanel (443)  hr-staging.contoh.id
              ├─ /api/ /healthz → 127.0.0.1:8084 (eraya-hr-api, systemd)
              └─ selain itu → /www/wwwroot/hr/web (SPA)
            eraya-hr-worker (systemd) · PostgreSQL 127.0.0.1:5443 · Redis 127.0.0.1:6393 (Docker)
```
**Cek dulu apakah HR sudah terpasang:** `systemctl cat humanix-api`. Bila ada, server itu memakai tata letak lama (`~/humanix-src`, `~/humanix-deploy`, update lewat `~/update-humanix.sh`); jangan ikuti panduan ini, karena portnya sama (8084) dan databasenya akan jadi dua.

**Jangan pakai data production.** Uji peralihan login menghapus sandi anggota IAS.

## 0. Prasyarat
- DNS `hr-staging` → IP server; situs dibuat di aaPanel (PHP: *Pure static*, root `/www/wwwroot/hr/web`), SSL aktif + Force HTTPS, "Anti-cross-site attack" dimatikan.
- Docker, `git`, `rsync`. Alat build (Go ≥ 1.27.4, Node 26, Bun): ikuti langkah 4 panduan IAS; bila IAS sudah dipasang di server ini, lewati.
- Hanya 80, 443, SSH, dan port panel yang terbuka.

## 1. Kode dan folder
```bash
sudo mkdir -p /www/wwwroot/hr/{api,web,deploy,backups}
git clone https://github.com/erayadigitalsolusindo/humanix.git ~/hr-src
sudo cp -r ~/hr-src/source/deploy/. /www/wwwroot/hr/deploy/
cp ~/hr-src/source/deploy/aapanel/build-release.sh ~/build-release-hr.sh
cp ~/hr-src/source/deploy/aapanel/{update-hr,cek-hr}.sh ~/
chmod +x ~/*-hr.sh
```

## 2. PostgreSQL + Redis
```bash
cd /www/wwwroot/hr/deploy/aapanel
sudo cp .env.example .env && sudo chmod 600 .env && sudo nano .env     # tiap sandi: openssl rand -hex 24
sudo docker compose up -d
sudo docker ps | grep hr_                                              # keduanya healthy
```

## 3. Konfigurasi aplikasi
```bash
sudo bash <<'EOF'
set -euo pipefail
D=/www/wwwroot/hr
get() { grep -E "^$1=" "$D/deploy/aapanel/.env" | head -1 | cut -d= -f2-; }
grep -q '=ganti$' "$D/deploy/aapanel/.env" && { echo "STOP: masih ada sandi contoh"; exit 1; }
[ -e "$D/api/.env" ] && { echo "STOP: api/.env sudah ada, tidak ditimpa"; exit 1; }
sed -e "s|GANTI_APP_PASSWORD|$(get ERAYA_HR_APP_PASSWORD)|" \
    -e "s|GANTI_OWNER_PASSWORD|$(get POSTGRES_PASSWORD)|" \
    -e "s|GANTI_REDIS_PASSWORD|$(get REDIS_PASSWORD)|" \
    -e "s|^SECRET_KEY=.*|SECRET_KEY=$(openssl rand -base64 32)|" \
    "$D/deploy/aapanel/env.api.example" > "$D/api/.env"
chmod 600 "$D/api/.env"; chown www:www "$D/api/.env"; echo "api/.env dibuat"
EOF
sudo nano /www/wwwroot/hr/api/.env     # WEB_BASE_URL dan SMTP
```

## 4. Rilis pertama
```bash
~/build-release-hr.sh
sudo SKIP_RESTART=1 bash /www/wwwroot/hr/deploy/aapanel/update.sh ~/hr-release.tar.gz
sudo cp ~/hr-src/source/deploy/aapanel/eraya-hr-{api,worker}.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now eraya-hr-api
sleep 10; curl -s http://127.0.0.1:8084/readyz; echo        # {"status":"ready"}
sudo systemctl enable --now eraya-hr-worker
```
Akun pemilik pertama:
```bash
read -rs -p 'Sandi: ' PW; echo
cd /www/wwwroot/hr/api && sudo -u www ./hr-bootstrap -email owner@contoh.id -password "$PW" -name 'Pemilik' -org 'Yayasan Uji' -company 'RS Uji'; unset PW; cd ~
```
Pemilik lupa kata sandi (tanpa `-email` = tampilkan email pemilik; semua sesi lamanya dikeluarkan):
```bash
read -rs -p 'Sandi baru: ' PW; echo
cd /www/wwwroot/hr/api && printf '%s' "$PW" | sudo -u www ./hr-bootstrap -reset-owner -email owner@contoh.id; unset PW; cd ~
```

## 5. Situs
Website → situs HR → Settings → Config:
- **Apache:** tempel `apache-site.conf` di dalam `<VirtualHost *:443>`. Aturan SPA sudah dibawa rilis sebagai `web/.htaccess`.
- **Nginx:** tempel `nginx-site.conf` di dalam `server { }`. Jangan bersama fitur Reverse proxy aaPanel.

Kedua berkas juga memuat header keamanan (HSTS, CSP, nosniff). `update-hr.sh` **tidak** memasangnya: tempel ulang bila berkasnya berubah, dan samakan alamat EraChat di baris CSP dengan `ERACHAT_URL` dan alamat LiveKit (`live.…`) dengan `LIVEKIT_URL` di EraChat. Selama header CSP itu belum ada, panel Chat menolak menyala. Cek: `cek-hr.sh`, atau `curl -sI https://<domain HR>/`.

Baris yang menimpa `X-Real-IP` dan `True-Client-IP` jangan dihapus: tanpanya batas percobaan login bisa diakali. Di balik Cloudflare, pakai baris khusus Cloudflare di `apache-site.conf` (Nginx: `set_real_ip_from`), kalau tidak semua pengguna terbaca memakai IP Cloudflare.

```bash
DOMAIN=hr-staging.contoh.id ~/cek-hr.sh
```

## 6. Backup dan update
- aaPanel → Cron → harian: `bash /www/wwwroot/hr/deploy/aapanel/backup.sh`
- Update: `~/update-hr.sh`, atau `BRANCH=nama-cabang ~/update-hr.sh` untuk menguji cabang. Bila `update.sh`, `backup.sh`, atau skrip `~/*-hr.sh` berubah di repo, salin ulang (langkah 1).
- Mundur: program lama ada di `api/hr-*.prev`; bila migrasinya tidak cocok, pulihkan `backups/pre-update-*.dump`.

## 7. Uji login IAS lewat HR
IAS staging harus sudah versi terbaru. Ikuti `docs/PERALIHAN-LOGIN-IAS.md`; `.env` HR ada di `/www/wwwroot/hr/api/.env`, dan mulai ulang berarti `sudo systemctl restart eraya-hr-api eraya-hr-worker`. Coba juga langkah **Membatalkan**, karena belum pernah diuji ujung ke ujung.
