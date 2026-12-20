# Perbandingan Opsi Absensi Wajah — Eraya HR

> Dokumen pendamping `PRD-ERAYA-HR.md` §6.5 dan `RENCANA-REPO-ERAYA-HR.md` §5.
> Status: riset v0.1 (Des 2026). Harga adalah contoh dari sumber publik dan bisa berubah; cek ulang sebelum beli.
> Kebutuhan: verifikasi **1:1** (karyawan sudah login, cocokkan wajah dengan templat miliknya), liveness/anti-tipu, cepat (< 1–2 detik), jalan di Android+iOS, sebisa mungkin **offline**, data biometrik tetap aman (UU PDP).

---

## 1. Ringkasan pilihan

| Kode | Opsi | Cocok untuk | Putusan |
|---|---|---|---|
| **A** | On-device, komponen open-source (ML Kit + model embedding Apache-2.0) | Eraya HR paket Elite/Champion | **Disarankan (utama)** |
| **B** | SDK komersial on-device (FacePlugin, Regula, Innovatrics, dll.) | Bila ingin cepat jadi & berani bayar lisensi | Cadangan bila A gagal kalibrasi |
| **C** | Server self-hosted (InsightFace/ArcFace) | Verifikasi ulang di server, dedup enrollment | **Pelengkap opsional**, bukan pengganti A |
| **D** | Cloud API (AWS Rekognition, Azure Face, Face++) | Prototipe atau perusahaan yang minta vendor terkelola | Opsional, tidak disarankan untuk volume absensi harian |
| **E** | Non-wajah: GPS + selfie manual, QR/NFC | Paket Gratis, fallback bila wajah gagal | Wajib ada sebagai fallback |

Catatan penting soal lisensi: **model pralatih InsightFace/ArcFace (buffalo_l, antelopev2, dsb.) dan bobot MobileFaceNet/ArcFace riset hanya boleh untuk non-komersial.** Kode InsightFace MIT, tetapi bobot modelnya tidak. Untuk produk komersial pilih bobot berlisensi permisif (contoh SFace Apache-2.0, AuraFace Apache-2.0) atau beli lisensi komersial.

---

## 2. Perbandingan detail

Skala: ⭐=kurang, ⭐⭐⭐⭐⭐=sangat baik. Perkiraan biaya memakai asumsi ilustrasi 1 USD ≈ Rp16.500; volume contoh **500 karyawan × 2 presensi × 22 hari = 22.000 verifikasi/bulan**.

| Kriteria | A. On-device open-source | B. SDK komersial on-device | C. Server self-hosted | D. Cloud API |
|---|---|---|---|---|
| Akurasi (embedding umum) | Tinggi (SFace ~99,6% LFW; AuraFace/ArcFace kelas ~99,7%) | Tinggi, teruji vendor | Tinggi (ArcFace ResNet-50 ~99,8% LFW) | Sangat tinggi, terkelola |
| Liveness / anti-tipu | Perlu dirakit: tantangan gerak acak + model anti-spoof ringan (~1–4 MB) | Sudah termasuk (aktif/pasif), sering bersertifikat iBeta | Tergantung model/tambahan; biasanya hanya pasif | Tersedia (AWS Face Liveness terpisah) |
| Kecepatan | Cepat: deteksi + embedding puluhan ms di HP menengah; total < 1 dtk | Cepat (native) | Bergantung jaringan: 0,5–3 dtk | 0,5–3 dtk + unggah foto |
| Offline | **Ya, penuh** (model dibundel di app) | Umumnya ya | Tidak | Tidak |
| Privasi / UU PDP | Terbaik: wajah & embedding tidak keluar HP; server hanya terima embedding/skor | Baik, tetap on-device | Data biometrik ke server sendiri (kendali penuh) | Data keluar ke luar negeri/pihak ketiga → butuh dasar & evaluasi kepatuhan |
| Biaya lisensi | Rp0 untuk model Apache-2.0/MIT | Lisensi per perangkat/per tahun atau per verifikasi; harga nego (umumnya jutaan rupiah/tahun per app atau per device) | Rp0 untuk kode; **lisensi komersial model InsightFace nego**; server CPU cukup untuk beban kecil | AWS: CompareFaces $0,001/gambar; Face Liveness $0,015/cek. Contoh 22.000/bln: ±$22 compare + ±$330 liveness ≈ **$350/bln (±Rp5,8 jt)**; Azure/Face++ berbayar per transaksi juga |
| Biaya operasional | Nyaris nol per presensi | Nol per presensi (bayar lisensi di muka) | Server + ops (kecil) | Tumbuh linear dengan jumlah karyawan & presensi; makin mahal saat skala naik |
| Usaha implementasi | **Paling berat**: plugin native kotlin/swift, pipeline, tuning ambang, uji liveness | Sedang: integrasi SDK + bereskan lisensi & kontrak | Sedang: layanan Python/ONNX + antrean | **Paling ringan**: panggil API |
| Kontrol & vendor lock-in | Penuh, kode & model di tangan sendiri | Terkunci SDK vendor | Penuh (kecuali model berlisensi) | Terkunci vendor & region |
| Kepatuhan lisensi komersial | Aman bila pakai bobot Apache-2.0 (SFace/AuraFace) atau beli lisensi | Aman (kontrak) | Wajib lisensi komersial InsightFace atau bobot permisif | Aman (kontrak layanan) |
| Ketergantungan HP | Kualitas tergantung kamera & cahaya; perlu uji lintas perangkat | Sama, tapi vendor sudah uji banyak perangkat | Foto harus jelas; tergantung jaringan | Sama + kualitas jaringan |

---

## 3. Cara kerja tiap opsi (singkat)

Semua opsi wajah memakai ide yang sama: wajah diubah menjadi **vektor embedding** (mis. 128–512 angka), lalu kemiripan dua vektor dihitung (*cosine similarity*). Bedanya **di mana** proses itu terjadi dan **siapa** yang menyediakan model.

- **A. On-device open-source.** Di HP: ML Kit Face Detection (gratis, deteksi + landmark) → liveness tantangan gerak acak + model anti-spoof → luruskan & potong wajah → model embedding TFLite/LiteRT (SFace 128 angka ±19–37 MB, atau AuraFace Apache-2.0) → cocokkan dengan templat tersimpan (1:1) → kirim skor + embedding sesi + GPS + attestation ke server. Server memverifikasi ulang ambang, geofence, perangkat, dan mencatat presensi. Bisa 100% offline lalu unggah belakangan.
- **B. SDK komersial on-device.** Alur sama dengan A, tetapi deteksi, embedding, liveness, dan anti-spoof sudah satu paket SDK (Kotlin/Swift, sebagian ada plugin Flutter). Kelebihan: liveness biasanya lebih matang dan ada dukungan vendor. Kekurangan: biaya lisensi, kontrak, ukuran aplikasi, dan ketergantungan vendor.
- **C. Server self-hosted.** HP mengambil foto pendek/beberapa frame → kirim ke server → server menjalankan InsightFace (deteksi SCRFD + embedding ArcFace) → bandingkan dengan templat. Akurasi tinggi dan mudah diaudit, tetapi tidak bisa offline dan foto biometrik meninggalkan HP.
- **D. Cloud API.** HP kirim foto ke AWS Rekognition `CompareFaces` / Azure Face / Face++. Paling cepat dibangun, tetapi data biometrik keluar ke pihak ketiga, butuh internet, dan biaya liveness ($0,015/cek) mendominasi.
- **E. Non-wajah (fallback & paket Gratis).** GPS + selfie yang ditinjau HR (untuk paket Gratis), QR/NFC di lokasi, atau PIN + koreksi HR bila wajah gagal cocok. Tidak membuktikan identitas sekuat biometrik, tetapi menjamin karyawan tetap bisa absen.

---

## 4. Rekomendasi

**Utama: Opsi A + verifikasi server (gabungan ringan dengan C).**
1. HP (Flutter + plugin native `face_attendance`): deteksi ML Kit, liveness tantangan gerak acak, anti-spoof ringan, embedding **SFace atau AuraFace** (Apache-2.0, aman komersial), cocokkan 1:1 lokal, simpan antrean offline terenkripsi.
2. Server Go: verifikasi ulang skor/ambang, geofence, mock location, device binding, Play Integrity/App Attest, idempotensi, audit. Opsional: simpan templat terenkripsi dan lakukan pembandingan ulang dengan model yang sama di server (Go onnxruntime) untuk kasus sengketa.
3. Fallback: PIN + persetujuan atasan/koreksi HR. Paket Gratis tetap GPS + selfie tinjauan HR.

**Kapan pilih opsi lain:**
- Pilih **B** bila tenggat rilis sangat ketat dan anggaran lisensi tersedia, atau bila uji serangan (foto cetak, layar HP, video, topeng) pada opsi A belum memenuhi standar.
- Pilih **D** hanya untuk prototipe/MVP cepat atau bila pelanggan meminta vendor terkelola; hitung dulu biaya liveness bulanan.
- Jangan pakai **C murni** sebagai satu-satunya jalur karena tidak bisa offline dan mengirim foto mentah ke server.

---

## 5. Perkiraan biaya 3 tahun (ilustrasi, 500 karyawan)

| Pos biaya | A (on-device OSS) | B (SDK komersial) | D (AWS) |
|---|---|---|---|
| Lisensi model | Rp0 (SFace/AuraFace Apache-2.0) | Nego vendor; asumsi ilustrasi Rp30–100 jt/tahun atau per perangkat | Rp0 |
| Biaya per presensi | Rp0 | Rp0 (sudah di lisensi) | ±$0,016/verifikasi (compare + liveness) |
| 22.000 verifikasi/bulan | Rp0 | Rp0 | ±$352/bln ≈ Rp5,8 jt → ±Rp70 jt/tahun → **±Rp210 jt/3 tahun** |
| Pengembangan awal | Lebih tinggi (plugin native, tuning, uji liveness) | Lebih rendah | Paling rendah |
| Server | Server HR biasa (verifikasi ringan) | Sama | Sama + tak ada beban ML |

Angka ini belum termasuk biaya pengembangan. Untuk pemakaian jangka panjang dan skala besar, A hampir selalu lebih murah; D mahal karena biaya liveness per cek.

---

## 6. Risiko & hal wajib diuji sebelum rilis

| Risiko | Mitigasi |
|---|---|
| Lisensi model tidak komersial (ArcFace/InsightFace/MobileFaceNet riset) | Pakai bobot Apache-2.0 (SFace/AuraFace) atau beli lisensi; catat lisensi tiap model di repo |
| Foto cetak / layar / video lolos | Uji serangan nyata; wajib tantangan gerak acak + anti-spoof pasif + device binding + verifikasi server |
| Akurasi beda antar warna kulit, hijab, masker, kacamata, cahaya | Uji pada data nyata & beragam; kalibrasi ambang (awal 0,45–0,65 untuk SFace, wajib diukur); siapkan fallback |
| Wajah kembar / kualitas kamera rendah | Ambang ganda (terima/tolak/ulang); batas percobaan; eskalasi ke HR |
| Data biometrik (UU PDP) | Persetujuan karyawan, enkripsi templat, retensi & hapus saat keluar, jangan log wajah, tujuan dibatasi untuk presensi |
| Mock location & HP root | Play Integrity/App Attest, deteksi lokasi palsu, tolak perangkat tidak sah |
| Model anti-spoof open-source | Cek lisensi (mis. MiniFASNet/Silent-Face-Anti-Spoofing) sebelum dipakai komersial; bila ragu latih/uji sendiri atau gunakan SDK B |

---

## 7. Sumber

- TypeSafe AI / Jev: https://typesafe.ai/ , https://docs.typesafe.ai/
- Perbandingan model on-device (YuNet, BlazeFace, SFace, ArcFace MobileFaceNet): https://margelo.com/blog/on-device-face-recognition-react-native
- Contoh pipeline offline on-device (ML Kit + MobileFaceNet/TFLite): https://github.com/chxmq/drishti
- FacePlugin SDK Android on-device: https://faceplugin.com/face-recognition-sdk-android
- Paket Flutter on-device: https://pub.dev/packages/face_recognition_engine
- Lisensi InsightFace (kode MIT, model non-komersial): https://github.com/deepinsight/insightface
- Lisensi SFace/AuraFace (Apache-2.0) dan catatan bobot non-komersial: https://yakhyo.github.io/uniface/license-attribution
- Harga AWS Rekognition (per gambar & Face Liveness): https://aws.amazon.com/rekognition/pricing/ , https://sightradar.com/blog/aws-rekognition-pricing

---

## 8. Spesifikasi opsi gratis untuk pilot (RSU Banyumanik 2)

**Jawaban singkat: bisa, dan cocok untuk tahap merintis.** Opsi A (on-device) memakai komponen gratis yang aman untuk komersial. Pengenalan wajah berjalan di HP karyawan, jadi server HR tidak perlu GPU. Biaya yang tetap ada: sewa server, domain, dan akun toko aplikasi (bukan lisensi wajah).

### 8.1 Komponen gratis yang dipakai

| Bagian | Komponen | Lisensi / biaya |
|---|---|---|
| Deteksi wajah + titik wajah | Google ML Kit Face Detection (on-device) | Gratis |
| Ubah wajah jadi angka (embedding) | SFace (128 angka) atau AuraFace | Apache-2.0, gratis komersial |
| Liveness (anti-foto/video) | Tantangan gerak acak: kedip, toleh kiri/kanan, senyum | Dibuat sendiri di plugin, Rp0 |
| Anti-spoof pasif | Model ringan, atau andalkan liveness aktif + cek server bila lisensi belum jelas | Rp0 (opsi aman: tanpa model pasif dulu) |
| Pencocokan 1:1 | Cosine similarity di HP, ambang dicek ulang di server Go | Rp0 |
| Pencatatan presensi | Backend Go + PostgreSQL 16 + Redis | Software gratis; bayar server |

Catatan: bila model anti-spoof pasif belum jelas lisensinya, jangan dipakai di produk komersial. Mulai dengan liveness tantangan gerak + device binding + verifikasi server, lalu uji serangan nyata (foto cetak, layar, video).

### 8.2 Kebutuhan di sisi karyawan (HP)

- Android 8.0 ke atas (API 26), RAM minimal 3 GB, kamera depan minimal 5 MP, prosesor ARM64. iOS 13 ke atas bila nanti dibuat.
- Ukuran tambahan aplikasi untuk model: sekitar 25–45 MB (detektor + embedding).
- Bisa dipakai **offline**: verifikasi jalan tanpa internet, antrean diunggah saat online.
- Karyawan yang tidak punya HP layak / HP lama: sediakan **1 tablet Android di pintu masuk tiap area** (mode kios: pilih nama/ID atau scan QR kartu pegawai → verifikasi wajah). Satu tablet cukup untuk ±100–150 orang per shift.
- Enrollment: 3–5 foto wajah per karyawan dengan panduan di layar; ulangi bila skor rendah.

### 8.3 Kebutuhan server (tidak ada GPU)

Skala RSU Banyumanik 2 (RS tipe C swasta, ±105 tempat tidur, perkiraan 150–300 pegawai; asumsi 250 pegawai × 2 presensi × 30 hari ≈ 15.000 verifikasi/bulan):

| Tahap | Spesifikasi | Cukup untuk |
|---|---|---|
| Pilot (≤100 pegawai) | 2 vCPU, 4 GB RAM, 60 GB SSD | Semua layanan di satu VPS: backend, web, Postgres, Redis |
| Produksi RS ini (≤300 pegawai) | 4 vCPU, 8 GB RAM, 100–160 GB SSD | Sama, ditambah backup harian |
| Naik skala (beberapa RS) | Pisahkan Postgres + Redis ke VPS sendiri; backend bisa 2 replika | 500+ pegawai per tenant |

- OS Ubuntu 24.04 LTS, HTTPS wajib (`hr.erayadigital.co.id`), backup Postgres harian + salin ke luar server.
- Beban jaringan per presensi kecil (hanya embedding, skor, GPS — beberapa KB), bukan foto. Foto tidak disimpan server.
- Server tidak menjalankan model wajah; verifikasi ulang di server hanya hitung skor dan cek aturan.

### 8.4 Biaya yang tetap keluar (perkiraan)

| Pos | Perkiraan |
|---|---|
| VPS pilot | Rp150–400 ribu/bulan (2 vCPU, 4 GB) |
| Domain + HTTPS | Rp200 ribu/tahun (subdomain di domain Eraya bisa Rp0) |
| Google Play Console | $25 sekali bayar (±Rp400 ribu) |
| Apple Developer (bila rilis iOS) | $99/tahun (±Rp1,6 juta) — bisa ditunda, Android dulu |
| Internet RS + perangkat | Pakai yang sudah ada |

Lisensi wajah: **Rp0**. Bandingkan dengan AWS Rekognition ±Rp5,8 juta/bulan untuk 22.000 verifikasi (lihat §5).

### 8.5 Yang perlu diuji sebelum ditawarkan ke RS

1. Uji lapangan 20–30 pegawai: akurasi saat memakai masker, hijab, kacamata, cahaya lorong rumah sakit, dan setelah lembur malam.
2. Uji serangan: foto cetak, tampilan layar HP, video, dan foto wajah rekan kerja.
3. Ukur waktu verifikasi (target < 2 detik) di HP kelas menengah-bawah.
4. Siapkan fallback: PIN + persetujuan atasan, dan kios tablet.
5. Dokumen kepatuhan UU PDP: formulir persetujuan karyawan, kebijakan retensi dan hapus data biometrik saat karyawan keluar.
