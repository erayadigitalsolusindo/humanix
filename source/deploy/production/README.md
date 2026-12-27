# Production: HR + IAS di satu server dengan Docker

Untuk Ubuntu Server LTS tanpa panel. Staging memakai jalur lain: [aaPanel](../aapanel/DEPLOY-AAPANEL.md).

```
Internet ──► gateway (Caddy, satu-satunya yang membuka port 80/443, HTTPS otomatis)
               ├─ hr.contoh.id  → hr-api, hr-web   (proyek eraya-hr-prod: + worker, postgres, redis, backup, monitor)
               └─ ias.contoh.id → ias-api, ias-web (proyek ias-prod: + postgres, redis, backup, monitor)
```
Database dan Redis tiap aplikasi terpisah dan tidak terbuka ke luar. Ganti `contoh.id` dengan domain Anda.

## 0. Server
- Disk: RAID 1. Database sebaiknya di SSD; lalu isi `PG_RANDOM_PAGE_COST=1.1`.
- DNS `hr` dan `ias` → IP publik server. Router meneruskan port 80 dan 443 (TCP, serta 443 UDP) ke server. Port lain, termasuk iDRAC, tidak dibuka ke internet.
- Pasang Docker Engine resmi (Compose ≥ 2.30): https://docs.docker.com/engine/install/ubuntu/
- **Tanpa IP publik atau port 80/443 tidak bisa dibuka:** sertifikat otomatis tidak bisa terbit. Pakai sertifikat dari CA umum: taruh di `gateway/certs/` dan isi `TLS` di `gateway/.env`, lalu perbarui sendiri sebelum kedaluwarsa. Jangan sertifikat buatan sendiri: ditolak HP karyawan dan server IAS.

## 1. Kode
```bash
sudo mkdir -p /opt/eraya && sudo chown "$USER" /opt/eraya && cd /opt/eraya
git clone https://github.com/erayadigitalsolusindo/humanix.git hr
git clone https://github.com/erayadigitalsolusindo/ias.git ias
```

## 2. Gateway
```bash
cd /opt/eraya/hr/source/deploy/gateway
cp .env.example .env && nano .env        # HR_DOMAIN, IAS_DOMAIN, ERACHAT_ORIGIN (bila memakai panel Chat)
docker compose up -d
```

## 3. HR
```bash
cd /opt/eraya/hr/source/deploy/production
cp .env.example .env && chmod 600 .env && nano .env
docker compose up -d --build --wait
docker compose ps                        # api dan postgres: healthy
```
Akun pemilik pertama (sandi tidak masuk riwayat shell):
```bash
read -rs -p 'Sandi: ' PW; echo
docker compose exec api bootstrap -email owner@contoh.id -password "$PW" -name 'Pemilik' -org 'Yayasan Contoh' -company 'RS Contoh'; unset PW
```
**Simpan salinan `.env` di luar server.** Tanpa `SECRET_KEY`, templat wajah, MFA, dan secret integrasi di backup tidak bisa dibuka.

## 4. IAS
```bash
cd /opt/eraya/ias/source/deploy/production
cp .env.example .env && chmod 600 .env && nano .env
docker compose up -d --build --wait

cd /opt/eraya/hr/source/deploy/gateway
cp sites/ias.caddy.example sites/ias.caddy
docker compose exec caddy caddy reload --config /etc/caddy/Caddyfile
```
Memindahkan data IAS yang sudah ada: pulihkan dump-nya dan **pakai `SECRET_KEY` lama**.

## 5. Login IAS lewat HR
Setelah keduanya jalan normal dan owner IAS sudah mencoba sandinya, ikuti [PERALIHAN-LOGIN-IAS.md](../../../docs/PERALIHAN-LOGIN-IAS.md). Setelah mengubah `.env`, jalankan `docker compose up -d` di folder aplikasinya. `restart` saja tidak membaca `.env` baru.

## 6. Backup
Otomatis tiap 6 jam ke `BACKUP_DIR`, disimpan 14 hari. Jadi data yang bisa hilang paling banyak sekitar 6 jam terakhir.

**Wajib disalin ke luar server.** Siapkan tujuan sekali, lalu isi `BACKUP_REMOTE=offsite:hr-backup` di `.env` dan `docker compose up -d`:
```bash
docker compose run --rm --entrypoint sh backup -c 'apk add -q rclone && rclone config'     # beri nama: offsite
docker compose exec backup sh /backup.sh sekali                                            # harus muncul "salin ok"
```
Berkas lama di tujuan tidak dihapus otomatis; atur masa simpannya di penyedia. IAS punya backup sendiri: `ias/source/deploy/staging/README.md`.

Latihan memulihkan ke database lain (lakukan sebelum dipakai, lalu berkala):
```bash
docker compose exec backup sh -c 'f=$(ls -t /backups/hr-*.dump | head -1); createdb -h postgres -U eraya_hr pulih && pg_restore -h postgres -U eraya_hr -d pulih --exit-on-error "$f" && psql -h postgres -U eraya_hr -d pulih -c "select count(*) from employees"; dropdb -h postgres -U eraya_hr pulih'
```

## 7. Update
```bash
/opt/eraya/hr/source/deploy/production/update.sh
```
Urutan: ambil kode → build → backup → ganti wadah → migrasi otomatis → tunggu sehat. Aplikasi terputus beberapa detik. Uji di staging dulu; migrasi hanya maju, jadi mundur berarti memulihkan backup.

IAS: `cd /opt/eraya/ias/source/deploy/production && git pull --ff-only && docker compose up -d --build --wait`.

## 8. Pembagian RAM (server 32 GB)
| Bagian | Batas | Ubah lewat |
|---|---|---|
| PostgreSQL IAS | 8 GB | `PG_MEM`, `PG_SHARED_BUFFERS`, `PG_CACHE` di `.env` IAS |
| PostgreSQL HR | 6 GB | sama, di `.env` HR |
| API, worker, web, Redis, backup | ±5 GB untuk keduanya | `mem_limit` di compose |

Sisanya dipakai sistem dan cache disk. Bila RAM ditambah: `PG_SHARED_BUFFERS` ± seperempat `PG_MEM`.

## 9. Aplikasi baru
Sambungkan wadahnya ke jaringan `eraya_proxy` dengan alias, tambah satu berkas di `gateway/sites/`, lalu muat ulang Caddy (langkah 4). Agar bisa login lewat HR, aplikasinya harus mendukung OIDC dan didaftarkan di kode HR.

## Masalah umum
| Gejala | Penyebab |
|---|---|
| `network eraya_proxy ... could not be found` | Gateway belum dinyalakan (langkah 2) |
| Sertifikat tidak terbit | DNS belum mengarah, atau port 80/443 belum diteruskan: `docker compose logs caddy` |
| 502 | API belum sehat: `docker compose logs --tail 50 api` |
| `SECRET_KEY must be 32 bytes` | Belum diisi dengan `openssl rand -base64 32` |
| Sandi database salah setelah `.env` diubah | Sandi hanya terbaca saat volume dibuat; ubah juga lewat `ALTER ROLE` |
