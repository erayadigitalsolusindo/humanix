# HR + IAS di komputer sendiri (Docker)

Satu perintah menyalakan HR, IAS, database, Redis, dan penampung email. Tidak perlu memasang Go atau Bun. Datanya kosong dan terpisah dari server maupun dari `docker-compose.dev.yml`.

| Alamat | Isi |
|---|---|
| http://hr.localhost:8090 | HR |
| http://ias.localhost:8090 | IAS (login lewat HR) |
| http://localhost:8028 | Semua email yang dikirim aplikasi |

Pakai Chrome, Edge, atau Firefox. Alamat `.localhost` otomatis menunjuk ke komputer ini, tanpa mengubah berkas hosts.

## Pertama kali

Syarat: Docker Desktop menyala, dan folder `eraya_accounting` bersebelahan dengan `eraya_hr`. Kalau letaknya lain, setelah langkah 1 tambahkan `IAS_SOURCE=D:/alamat/eraya_accounting/source` di `.env`.

Semua perintah dijalankan di PowerShell dari folder `source/deploy/local`.

1. Buat kunci acak (`.env`). Aman diulang, `.env` yang sudah ada tidak diubah.

   ```powershell
   docker run --rm -v "${PWD}:/w" -w /w node:26-slim node env.mjs
   ```

2. Bangun dan nyalakan. Yang pertama butuh beberapa menit.

   ```powershell
   docker compose up -d --build --wait
   ```

3. Buat akun pemilik HR dan perusahaannya. Ganti email, sandi (minimal 8 karakter), dan namanya.

   ```powershell
   docker compose exec hr-api bootstrap -email pemilik@contoh.id -password "GantiSandiIni" -name "Pemilik" -org "RS Contoh" -company "RS Contoh"
   ```

4. Masuk ke HR, lalu verifikasi email Anda: klik foto akun → **Profil Saya** → **Kirim Tautan Verifikasi**. Emailnya muncul di http://localhost:8028; klik tautannya. Tanpa ini IAS menolak akun Anda.
5. Buka menu **Perusahaan**, klik ikon pensil, isi **Kode**, centang **Hubungkan ke IAS**, lalu **Simpan**. Perusahaan yang sama dibuat di IAS dan statusnya menjadi **Terhubung**.
6. Muat ulang halaman, buka **Portal**, lalu pilih IAS. Anda langsung masuk tanpa sandi lagi.

## Sehari-hari

| Keperluan | Perintah |
|---|---|
| Menyalakan | `docker compose up -d --wait` |
| Memasang perubahan kode | `docker compose up -d --build --wait` |
| Mematikan, data tetap ada | `docker compose down` |
| Melihat status | `docker compose ps` |
| Melihat log | `docker compose logs -f hr-api ias-api` |
| Mengulang dari nol, **semua data lokal hilang** | `docker compose down -v` |

Migrasi database berjalan sendiri setiap API menyala. Untuk mengubah tampilan sambil langsung melihat hasilnya, pakai cara tanpa Docker di `docs/DEV-ENV.md`.

## Bila bermasalah

- **`jalankan dulu env.mjs`**: langkah 1 belum dijalankan.
- **Port 8090 atau 8028 sudah dipakai**: matikan aplikasi yang memakainya. Port 8090 tertulis di beberapa tempat (compose dan Caddyfile), jadi jangan hanya diganti di satu baris.
- **Email akun belum diverifikasi di HR**: kerjakan langkah 4, lalu klik **Kirim ulang** di menu Perusahaan.
- **IAS tidak terbuka atau meminta login terus**: pastikan alamatnya persis seperti tabel di atas, bukan `localhost:8090` atau `127.0.0.1:8090`.
- **Status jurnal payroll tidak berubah sendiri setelah diposting di IAS**: IAS tidak mengirim webhook ke alamat lokal. Klik **Cek status IAS** di HR.

Hanya untuk komputer sendiri: sandi database di sini tertulis di berkas compose. Untuk server, lihat `source/deploy/production/README.md`.
