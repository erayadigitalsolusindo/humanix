# Peralihan: login IAS lewat Eraya HR

Setelah peralihan, username, kata sandi, dan MFA hanya diatur di HR. Kerjakan berurutan, di luar jam sibuk. Sisi IAS (aturan sandi dan pembatalan) dirinci di `eraya_accounting/docs/PERALIHAN-LOGIN-HR.md`.

> **Tidak bisa dibalik:** saat anggota pertama kali masuk ke IAS lewat HR, kata sandi dan MFA lokal IAS-nya dihapus. Membatalkan peralihan **tidak** mengembalikannya; anggota harus membuat sandi baru lewat "Lupa kata sandi" di IAS.

Yang tetap punya sandi lokal IAS: pemilik (owner) perusahaan IAS dan pengelola platform IAS, sebagai jalan masuk darurat bila HR mati.

## 1. Persiapan (belum mengubah cara login)

1. Cadangkan kedua database.
2. Pasang versi baru IAS dan HR beserta migrasinya, **tanpa** mengisi env baru di bawah.
3. Kedua domain memakai HTTPS, dan server IAS bisa membuka domain HR.
4. Pastikan setiap owner dan pengelola platform IAS punya sandi lokal IAS dan sudah mencobanya. Yang selama ini hanya memakai Eraya SSO membuatnya dulu di IAS → Keamanan.
5. Di IAS → Pengaturan → API, tambahkan scope `members:write` dan `roles:write` ke kunci yang dipakai HR (HR: `/settings/ias`). `roles:write` dipakai tab **Peran IAS** di `/members`.

## 2. Cocokkan akun

Akun ditautkan lewat **email yang sama** dan terverifikasi di HR. Di HR `/members`, centang IAS dan pilih perannya untuk setiap orang. Status "menunggu sinkron" wajar sampai langkah 3 selesai.

Lalu cari akun IAS yang belum siap. Kedua skrip hanya membaca:

```bash
psql "$HR_DATABASE_OWNER_URL" -qAt -f eraya_hr/scripts/akun-untuk-ias.sql > akun-hr.txt
psql "$IAS_DATABASE_OWNER_URL" -q -v hr="$(cat akun-hr.txt)" -f eraya_accounting/scripts/akun-belum-di-hr.sql
rm akun-hr.txt
```

Hasil kosong = semua siap. Selain itu, samakan emailnya, verifikasi email di HR, atau beri akses IAS. Baris "TANPA sandi lokal" = owner yang akan terkunci bila HR mati; bereskan sebelum lanjut. Akun yang sengaja tidak dibuatkan pasangan tetap bisa masuk dengan sandi lokalnya.

## 3. Nyalakan (HR lalu langsung IAS)

1. **HR**, `source/backend/.env`, lalu mulai ulang API dan `cmd/worker`:

   ```
   WEB_BASE_URL=https://hr.contoh.id
   IAS_WEB_URL=https://ias.contoh.id
   IAS_SSO_CLIENT_SECRET=<openssl rand -hex 32>
   OIDC_SIGNING_KEY=<openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 | openssl base64 -A>
   ```

   Cek: `curl https://hr.contoh.id/api/oidc/.well-known/openid-configuration` menjawab 200. Sejak ini kartu IAS di portal memulai login lewat SSO, jadi langsung lanjut ke langkah berikut.
2. **IAS**, `.env`, lalu mulai ulang API:

   ```
   SSO_PROVIDER=hr
   SSO_ISSUER=https://hr.contoh.id/api/oidc
   SSO_CLIENT_ID=ias
   SSO_CLIENT_SECRET=<sama dengan IAS_SSO_CLIENT_SECRET>
   SSO_REDIRECT_URI=https://ias.contoh.id/auth/eraya/callback
   ```

3. `cmd/worker` HR harus terus berjalan: ia mengulang pengiriman akses dan logout yang gagal, tiap 5 menit.

## 4. Periksa

- HR `/members`: "menunggu sinkron" hilang dalam ±5 menit. Akun owner IAS tampil sebagai "IAS: owner", karena perannya hanya bisa diatur di IAS.
- Satu anggota: portal → IAS terbuka tanpa login ulang; keluar dari IAS ikut keluar dari HR dan sebaliknya; sandi lama IAS ditolak.
- Membuka domain IAS tanpa sesi langsung menuju login HR.
- Satu owner: masuk ke IAS dengan sandi lokal lewat `https://<domain IAS>/login?lokal=1`. Simpan alamat ini untuk keadaan HR mati.

Baru setelah itu umumkan ke semua pengguna.

### Satukan perusahaan

Sejak `SSO_PROVIDER=hr`, perusahaan ditambah dan diubah di HR (menu **Perusahaan**); tombol Tambah Perusahaan di IAS membuka halaman itu. Perbarui IAS dulu, lalu HR.

1. Tautkan dulu perusahaan yang sudah punya buku di IAS: pastikan kunci API-nya terisi di `/settings/ias`, lalu **Perusahaan → Ubah → Hubungkan ke IAS**. Pembukuannya tidak berubah, tetapi **nama di IAS mengikuti nama di HR**. Tanpa kunci API, buku baru yang dibuat.
2. Setelah itu perusahaan baru cukup ditambah di HR.
3. Akun yang membuat perusahaan dari HR menjadi owner di IAS tetapi belum punya sandi lokal di sana. Buat di IAS → Keamanan untuk keadaan HR mati.

## 5. Membatalkan

1. IAS: kosongkan `SSO_PROVIDER` dan kembalikan `SSO_*` yang lama, lalu mulai ulang API.
2. HR: kosongkan `OIDC_SIGNING_KEY`, lalu mulai ulang API. Kartu IAS kembali membuka halaman login IAS.
3. Anggota yang sandinya sudah dihapus memakai "Lupa kata sandi" di IAS, atau Eraya SSO bila dulu memakainya. Karyawan dengan email semu (`@tanpa-email.invalid`) tidak bisa menerima email; owner perlu mengundang mereka dengan email asli.
4. Akses yang diubah di HR selama pembatalan tetap "menunggu sinkron" karena issuer-nya tidak cocok lagi.
