# Rencana: HR sebagai pusat akun (SSO) dan portal untuk IAS

Status (23 Desember 2026): **tahap 1 sampai 4 selesai di kode, belum di-commit**. Peralihan di server belum dijalankan; langkahnya di `docs/PERALIHAN-LOGIN-IAS.md`. Menyentuh dua repo: `eraya_hr` dan `eraya_accounting` (IAS).

## Tujuan

- Username dan kata sandi dikelola di HR, dipakai untuk HR dan IAS.
- Admin HR mencentang akses per orang: HR, IAS, atau keduanya, beserta peran di IAS.
- Setelah login di HR, pengguna melihat portal dan membuka aplikasi tanpa login ulang.
- Halaman login IAS tetap ada, ditambah tombol "Masuk lewat Eraya HR".
- Keluar dari salah satu aplikasi berarti keluar dari keduanya.

Kedua aplikasi tetap memakai database dan deploy masing-masing.

## Kondisi sekarang

| Temuan | Akibat untuk rencana |
|---|---|
| IAS sudah menjadi klien OIDC (`internal/auth/eraya.go`: kode + PKCE, id_token RS256 lewat JWKS) | HR cukup menjadi server OIDC; alur login IAS hampir tidak berubah |
| IAS hanya mendukung satu `SSO_ISSUER` | Bila diarahkan ke HR, tombol Eraya SSO dan Google di instalasi IAS itu tergantikan |
| IAS memeriksa keanggotaan perusahaan di setiap permintaan | Mencabut keanggotaan memutus akses data tanpa menunggu token habis |
| HR sudah punya kredensial API IAS per perusahaan (`ias_credentials`, HMAC) | Bisa dipakai untuk memberi dan mencabut akses; perusahaan HR ↔ IAS sudah terpetakan |
| HR menyimpan sesi di localStorage, bukan cookie | Persetujuan SSO dilakukan halaman web HR yang memanggil API dengan token |
| `POST /api/v1/auth/login` HR tidak dibatasi laju | Wajib ditambah, karena login ini membuka semua aplikasi |
| Menonaktifkan karyawan di HR tidak memutus akunnya | Akses IAS harus ikut dicabut |

## Alur

1. Pengguna membuka kartu IAS di portal HR, atau menekan "Masuk lewat Eraya HR" di login IAS.
2. IAS (`/auth/eraya/start`) mengarahkan browser ke halaman HR `/sso/authorize`.
3. Bila belum login, HR menampilkan login (username/email, sandi, MFA) lalu kembali ke langkah ini.
4. HR memeriksa akses IAS akun itu. Tanpa akses: ditolak dengan pesan jelas.
5. HR menerbitkan kode sekali pakai (60 detik). IAS menukarnya dengan id_token dan membuat sesi sendiri.

## Logout dua arah

Sesi IAS yang dibuka lewat HR diikat ke sesi HR asalnya: id_token membawa `sid` (id sesi HR) dan IAS menyimpannya di `auth_sessions`.

- **Keluar dari IAS → HR ikut keluar.** IAS mencabut sesinya lalu mengarahkan browser ke `/api/oidc/oauth/logout` (sudah didukung IAS). Halaman `/sso/logout` mencabut dan menghapus sesi HR, lalu kembali ke login IAS.
- **Keluar dari HR → IAS ikut keluar.** Server HR mencabut sesinya lalu memanggil IAS untuk mengakhiri semua sesi dengan `sid` itu. Hal yang sama berlaku saat sesi HR dicabut dari daftar perangkat, atau sandi diganti.
- IAS memeriksa di setiap permintaan apakah sesi SSO sudah dicabut. Tanpa ini, token akses IAS masih berlaku sampai 15 menit setelah HR keluar.
- HR menandai sesi yang pernah membuka IAS (`auth_sessions.ias_company_id`) dan menghapus tanda itu setelah IAS menjawab. Bila IAS mati, HR tetap keluar dan `cmd/worker` mengulang panggilan (tiap 5 menit).
- Hanya sesi di browser itu yang berakhir. Sesi di komputer lain dan aplikasi mobile HR tetap masuk.
- Login IAS dengan sandi lokal (owner darurat) tidak terikat ke HR, jadi tidak ikut keluar.
- Keluar otomatis IAS karena tidak ada aktivitas juga mengeluarkan HR. Ini terjadi bila pengguna memilih "keluar", atau memilih "kunci layar" tetapi belum punya PIN.

## Tahap 1: hak akses aplikasi dan portal (HR)

- Migrasi `0063_app_access`: kolom di `company_members`: `apps text[]` (isi `hr`, `ias`; bawaan `{hr}`; kosong = tanpa akses), `ias_role text`, `ias_sync_pending boolean`.
- Modul izin baru `app_access` (view, edit). Hanya pemegangnya yang boleh mengubah akses aplikasi, serta mengganti sandi atau memverifikasi email akun yang punya akses IAS. Tanpa ini, setiap pemegang `members:edit` bisa masuk ke IAS sebagai orang lain. Kedua jalur ganti sandi ikut dijaga: `directory/members.go` dan `employee/login.go`.
- `PUT /api/v1/members/{account_id}/apps` {apps, ias_role}; akses owner ke HR tidak bisa dicabut. Tercatat di `activity_log`.
- `Login` dan `Authenticate`: akun tanpa `hr` hanya bisa memakai `/api/v1/auth/*`, sehingga akun khusus IAS bisa login tetapi tidak bisa membuka data HR. Aplikasi mobile membutuhkan `hr`.
- Batas laju login di Redis per akun dan per IP, mengikuti pola `extapi`.
- Web: `/portal` (kartu HR dan IAS sesuai akses). Dua akses → portal tampil setelah login; hanya HR → langsung dasbor seperti sekarang; hanya IAS → portal berisi kartu IAS. Tautan portal di header.
- Web `/members`: centang HR/IAS dan pilihan peran IAS.

## Tahap 2: HR menjadi server OIDC (HR)

- Issuer: `<domain HR>/api/oidc`, jadi proxy `/api` yang ada cukup.
- `GET …/.well-known/openid-configuration`, `GET …/jwks`, `POST …/token` (`client_secret_post` + PKCE S256), `GET …/oauth/logout`.
- `POST /api/v1/auth/oidc/authorize` (Bearer): memeriksa klien, `redirect_uri` persis, dan akses `ias`, lalu mengembalikan alamat berisi kode. Kode disimpan di Redis dan dihapus saat dipakai.
- Halaman `/sso/authorize` dan `/sso/logout`. Halaman login HR menerima `next`, hanya path lokal.
- id_token RS256 memakai `golang-jwt` yang sudah terpasang. `sub` = id akun HR, sehingga ganti username atau email tidak memutus tautan.
- Env baru: `IAS_WEB_URL`, `IAS_SSO_CLIENT_SECRET`, `OIDC_SIGNING_KEY`. Klien hanya IAS, ditulis di konfigurasi; tabel klien dibuat saat ada aplikasi ketiga.

## Tahap 3: HR memberi dan mencabut akses di IAS (dua repo)

IAS, scope kunci API baru `members:write`:

| Endpoint | Fungsi |
|---|---|
| `GET /api/v1/roles` | Daftar peran untuk pilihan di HR |
| `PUT /api/v1/members/{sub}` {email, name, role} | Buat/tautkan akun, beri atau ubah peran |
| `DELETE /api/v1/members/{sub}` | Cabut keanggotaan perusahaan itu |
| `POST /api/v1/members/{sub}/logout` {sid?} | Akhiri sesi SSO dari satu sesi HR; tanpa `sid` = semua sesi SSO akun itu |

- Peran owner IAS tidak bisa diberikan, diubah, atau dicabut lewat API. Batas jumlah pengguna paket IAS tetap berlaku. Semua mencatat log aktivitas.
- Aturan IAS saat ini melarang hapus lewat kunci API. Mencabut anggota menjadi pengecualian sadar yang ditulis di dokumentasinya.
- HR menyimpan perubahan dulu (`ias_sync_pending = true`), langsung mengirim ke IAS, dan `cmd/worker` mengulang bila IAS mati. `/members` menampilkan "menunggu sinkron".
- Pemicu: akses diubah, karyawan dinonaktifkan (akses IAS dicabut; akses HR tetap seperti sekarang), dan sandi diganti (sesi IAS diakhiri).
- Karyawan tanpa email memakai email semu yang sudah ada, jadi tetap bisa masuk IAS.

**Hasil (selesai).** Berbeda atau lebih rinci dari rencana di atas:

- `issuer` wajib di ketiga endpoint anggota (`PUT` dan `logout` di badan, `DELETE` di query) dan harus sama dengan `SSO_ISSUER` IAS, agar salah konfigurasi tidak dianggap berhasil.
- Tautan yang dibuat `PUT` ke akun IAS yang sudah ada bersifat sementara sampai login SSO pertama dengan email yang sama. Tanpa ini pemegang kunci API satu perusahaan bisa masuk sebagai orang lain.
- Mencabut akses ikut mengakhiri sesi SSO akun itu, dan token akses IAS yang masih berlaku langsung ditolak (berlaku untuk semua sesi IAS).
- Email yang belum terverifikasi di HR tidak dikirim; statusnya "menunggu sinkron" beserta alasannya.
- Akun yang di IAS berperan owner tetap "menunggu sinkron": perannya hanya bisa diatur di IAS. Loginnya tidak terganggu.
- Belum ada jalur yang menghapus keanggotaan di HR; bila dibuat, wajib mencabut akses IAS lebih dulu.

## Tahap 4: login IAS dan peralihan (IAS)

- `SSO_ISSUER`, `SSO_CLIENT_ID`, `SSO_CLIENT_SECRET` diarahkan ke HR. Env `SSO_PROVIDER=hr` mengganti label tombol dan menyembunyikan tombol Google. Teks baru diisi di lima bahasa.
- Tanpa env itu IAS bekerja seperti sekarang, sehingga tetap bisa dipakai berdiri sendiri.
- Akun IAS lama ditautkan ke akun HR lewat email yang sama dan terverifikasi. Sebelum peralihan, buat daftar akun IAS yang belum punya pasangan di HR.
- **Wajib sebelum peralihan (sudah dikerjakan di tahap 3):** IAS menolak menautkan lewat email bila akun IAS itu sudah tertaut ke `sub` HR lain. Tanpa ini, orang yang kemudian memakai email atau username bekas orang lain di HR bisa masuk ke akun IAS lama. Aturan yang sama berlaku di `PUT /api/v1/members/{sub}` tahap 3.
- Setelah tertaut, sandi lokal IAS dihapus **kecuali owner IAS**, sebagai jalan masuk darurat bila HR mati. *(disetujui 23 Desember 2026)*

**Hasil (selesai).** Lebih rinci dari rencana di atas:

- Pengelola platform IAS (`platform_operators`, semua tingkat) juga tetap punya sandi lokal.
- Yang dihapus: sandi, MFA, kode pemulihan, dan sesi yang dibuka dengan sandi itu. Tautan `pending` tidak memicu penghapusan.
- Lupa, reset (termasuk tautan lama), ganti sandi, dan lepas tautan ditolak untuk akun itu. Pemilik yang diturunkan langsung kehilangan login sandi; anggota yang menjadi pemilik langsung boleh membuatnya.
- Opsi whitelabel "sembunyikan SSO" diabaikan di mode ini, karena anggota tidak punya cara masuk lain.
- Daftar akun tanpa pasangan: `scripts/akun-untuk-ias.sql` (HR) + `scripts/akun-belum-di-hr.sql` (IAS).
- Pendaftaran akun lokal di IAS ("Buat akun") tetap terbuka seperti sebelumnya.

## Pengujian

- HR: kode dipakai dua kali, kode kedaluwarsa, PKCE salah, `redirect_uri` berbeda, akun tanpa akses `ias`, akun khusus IAS membuka API HR, ganti sandi akun IAS tanpa `app_access:edit`, batas laju.
- IAS: beri/ubah/cabut akses, permintaan ulang, owner ditolak, kunci tanpa scope ditolak, akun perusahaan lain tidak tersentuh.
- Ujung ke ujung di dev: portal → IAS, login IAS → HR → IAS, akses dicabut saat sedang dipakai, logout dari HR dan dari IAS (browser yang sama keluar, perangkat lain tetap masuk), logout HR saat IAS mati, IAS mati saat mencabut akses, aplikasi desktop IAS.
- OpenAPI, `AGENTS.md`, dan panduan kedua repo diperbarui di tahap masing-masing.

## Risiko dan batas

- **HR mati = login baru ke IAS lewat HR tidak bisa.** Sesi IAS yang berjalan tetap hidup.
- IAS memercayai HR untuk seluruh instalasinya. Aman bila satu pemilik; jangan dipakai di IAS yang dihuni perusahaan milik pihak lain.
- Bila IAS mati saat pengguna keluar dari HR, sesi IAS baru berakhir setelah IAS hidup dan panggilan ulang berhasil.
- Peran yang diubah langsung di IAS tidak terbaca balik ke HR, dan tertimpa saat HR mengirim ulang.
- Produksi butuh HTTPS untuk kedua domain, dan server IAS harus bisa menjangkau domain HR.

## Tidak dikerjakan

Satu database untuk kedua aplikasi, pendaftaran aplikasi ketiga lewat layar, dan SSO aplikasi mobile.
