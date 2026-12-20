# Rencana Implementasi Live Tracking (HR-ATT-11) — Eraya HR

Dokumen rencana implementasi fitur Live Tracking (HR-ATT-11) untuk Eraya HR.
Sumber: PRD-ERAYA-HR.md §4.12.


HR-ATT-11 ditingkatkan ke prioritas S. Rencana implementasi mengikuti kemampuan GajiHub Live Tracking (https://gajihub.com/live-tracking/): pantau posisi & aktivitas karyawan lapangan secara real time berbasis GPS, riwayat rute harian, jarak tempuh otomatis, blokir fake GPS, laporan durasi per lokasi, integrasi ke payroll (insentif/jarak tempuh). Cocok untuk sales, driver, canvasser, teknisi.

**1. Tujuan & ruang lingkup**
- Tujuan: transparansi produktivitas tim lapangan; tekan manipulasi absensi/rute fiktif; hitung insentif berbasis jarak/kunjungan otomatis.
- Ruang lingkup: aplikasi mobile native (presensi + ESS) sebagai pengirim lokasi; backend HR sebagai penerima & penyimpan; web admin HR untuk monitoring & laporan.
- Bukan: pengganti absensi masuk/pulang; live tracking adalah fitur terpisah yang aktif saat karyawan bekerja di lapangan (perjalanan dinas/kunjungan klien).

**2. Aktor & skenario**
- Karyawan lapangan: mulai/akhiri sesi tracking; lokasi dikirim otomatis; kunjungan klien dicatat.
- Atasan/HR: lihat peta real time, riwayat rute, jarak tempuh, durasi per lokasi.
- Payroll: jarak tempuh & kunjungan masuk perhitungan insentif.

**3. Kemampuan (fitur)**
- Mulai/akhiri sesi live tracking (tombol di aplikasi mobile).
- Kirim lokasi periodik (mis. tiap 30–60 detik atau saat berpindah > X meter) dengan GPS + timestamp + akurasi.
- Deteksi mock location/fake GPS → tolak & tandai.
- Riwayat rute harian (polyline) per karyawan per tanggal.
- Jarak tempuh otomatis (haversine/road distance) per hari.
- Laporan durasi di setiap lokasi (check-in kunjungan klien).
- Status real time: "aktif", "diam", "menuju lokasi".
- Integrasi kunjungan klien: catat lokasi GPS saat kunjungan (HR-TT-02).
- Integrasi payroll: jarak tempuh & jumlah kunjungan masuk komponen insentif (HR-PR-01).
- Privasi: tracking hanya saat sesi aktif (jam kerja lapangan); berhenti saat sesi diakhiri; persetujuan karyawan.

**4. Data model (usulan)**
- `tracking_sessions`: id, employee_id, company_id, start_at, end_at, status (active/ended), device_id.
- `tracking_points`: id, session_id, employee_id, lat, lng, accuracy_m, recorded_at, is_mock (bool), speed, heading.
- `client_visits`: id, employee_id, client_id, session_id, lat, lng, arrived_at, left_at, duration_min, notes, photo_url.
- Indeks: (employee_id, recorded_at), (session_id, recorded_at).
- Retensi: titik lokasi disimpan N hari (mis. 90 hari) lalu agregat; rute harian disimpan 1 tahun.

**5. Backend (Go, chi, pgx)**
- Endpoint:
  - POST /api/tracking/sessions (mulai sesi)
  - PATCH /api/tracking/sessions/{id} (akhiri sesi)
  - POST /api/tracking/points (batch kirim titik; idempoten per (session_id, recorded_at))
  - GET /api/tracking/live (daftar karyawan aktif + posisi terakhir) — untuk web admin
  - GET /api/tracking/sessions/{id}/route (rute + jarak tempuh)
  - GET /api/tracking/reports (jarak tempuh, durasi per lokasi, per karyawan/per periode)
  - POST /api/tracking/visits (catat kunjungan klien)
- Validasi: token karyawan; cek mock location flag; rate limit per karyawan.
- Agregasi jarak tempuh: hitung di server dari titik (haversine) atau gunakan jarak dari OS (jika dikirim).
- Webhook/notifikasi: opsional alert bila karyawan keluar area (geofence) atau diam terlalu lama.

**6. Mobile (Flutter/Kotlin)**
- Service lokasi latar belakang saat sesi aktif (foreground service Android / significant location iOS).
- Kirim batch titik saat online; antrean offline (SQLCipher/Room/Isar) jika tidak ada jaringan; unggah saat online.
- Deteksi mock location (Android: Settings.Secure; iOS: simulasi) → tandai titik, tolak di server.
- UI: tombol mulai/akhiri, status, peta rute hari ini (opsional), jumlah kunjungan & jarak.

**7. Web admin (SvelteKit)**
- Halaman "Live Tracking": peta (Leaflet/Mapbox) dengan marker karyawan aktif, status, last update.
- Halaman riwayat rute: pilih karyawan + tanggal → polyline + jarak tempuh + durasi per lokasi.
- Laporan: jarak tempuh per karyawan/per periode, kunjungan klien, produktivitas.
- Izin: atasan/HR lihat timnya; karyawan lihat rute sendiri (opsional).

**8. Integrasi**
- Payroll: jarak tempuh & kunjungan → komponen insentif (HR-PR-01). Data masuk saat payroll dihitung (HR-PR-03).
- Kunjungan klien: client_visits terhubung ke HR-TT-02 (manajemen klien).
- Absensi: live tracking tidak menggantikan presensi masuk/pulang; bisa dipakai untuk verifikasi lokasi presensi (HR-ATT-02).

**9. Privasi & kepatuhan (UU PDP)**
- Tracking hanya saat sesi aktif; karyawan harus menyetujui; bisa dimatikan.
- Data lokasi termasuk data pribadi: enkripsi saat transit & simpan; akses ketat per peran; retensi jelas; hapus saat karyawan keluar.
- Informasi ke karyawan: tujuan tracking (produktivitas, insentif, keamanan).

**10. Anti-fake GPS**
- Tolak mock location (Android location.isFromMockProvider / iOS).
- Cek konsistensi: kecepatan tidak mungkin, lompatan jarak, akurasi.
- Ikat 1 perangkat per karyawan (HR-ATT-04).
- Verifikasi server: tandai titik mencurigakan; alert ke HR.

**11. Roadmap**
- F1 (Gratis/PRO): dasar presensi GPS (sudah ada).
- F4 (Champion): live tracking penuh (sesi, rute, jarak tempuh, kunjungan, laporan, integrasi payroll).
- MVP live tracking: mulai/akhiri sesi + kirim titik + peta real time + riwayat rute + jarak tempuh. Kunjungan klien & integrasi payroll di fase berikutnya.

**12. KPI keberhasilan**
- % karyawan lapangan yang memakai live tracking.
- Penurunan rute fiktif / manipulasi absensi.
- Akurasi jarak tempuh vs klaim manual.
- Waktu HR untuk rekap produktivitas turun.

**13. Risiko**
- Baterai HP (optimasi interval pengiriman).
- Privasi & penerimaan karyawan (sosialisasi & persetujuan).
- Akurasi GPS di area buruk (fallback, tandai akurasi rendah).
- Biaya peta (pilih provider dengan free tier: Leaflet + OSM, atau Mapbox/Google dengan kuota).

**14. Ketergantungan**
- HR-ATT-01/02/04 (presensi native, geofence, anti-fake).
- HR-TT-02 (manajemen klien).
- HR-PR-01/03 (komponen gaji & hitung payroll).
- Aplikasi mobile native (§6.4).

Rencana detail juga dicatat di file terpisah: `rencana-live-tracking.md` (workspace eraya_hr).

