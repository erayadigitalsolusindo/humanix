# ADR 0002 — Framework mobile: Kotlin + Jetpack Compose vs Flutter

- Status: **diterima sementara, dapat ditinjau ulang** (Des 2026)
- Konteks: `PRD-ERAYA-HR.md` §6.4–§6.5, `RENCANA-REPO-ERAYA-HR.md` §5, `ADR 0001`
- Cakupan: aplikasi karyawan (presensi wajah + ESS) di `source/mobile`

## Konteks

Eraya HR butuh aplikasi mobile untuk presensi (kamera depan, liveness, pencocokan wajah 1:1, GPS, antrean offline) dan ESS (cuti, slip gaji, riwayat). Target awal: pilot di RSU Banyumanik 2, mayoritas karyawan memakai Android, sebagian dokter/manajer mungkin memakai iPhone. Tim pengembang besar. Tampilan harus rapi dan interaktif seperti Gajihub, tetapi pengenalan wajah **tidak boleh** memakai LLM atau cloud wajib.

Dua pilihan utama:

1. **Kotlin + Jetpack Compose** — native Android.
2. **Flutter** — satu kode Dart untuk Android + iOS, bagian berat lewat plugin native.

## Perbandingan

| Kriteria | Kotlin + Jetpack Compose | Flutter |
|---|---|---|
| Platform | Android saja; iOS perlu Swift/SwiftUI terpisah (atau KMP) | Android + iOS dari satu kode |
| Desain rapi & interaktif | Bisa penuh (Material 3, animasi, grafik, komponen kustom) | Bisa penuh; tampilan Android/iOS bisa disamakan |
| Kamera & wajah | Akses langsung CameraX, ML Kit, LiteRT; frame kamera masuk analyzer tanpa perantara | Lewat plugin native; jembatan frame harus dihindari dengan menaruh pipeline di plugin |
| Liveness & anti-spoof | Native, paling mudah dikontrol | Native di plugin Kotlin/Swift; Flutter hanya mengatur alur |
| Performa | Paling ringan, ukuran APK kecil, latensi kamera paling rendah | Cepat; overhead kecil bila kamera/ML di plugin native |
| Offline & antrean | Room/SQLCipher, WorkManager | Isar/SQLCipher lewat plugin, workmanager/foreground task |
| Keamanan | Play Integrity, deteksi root, mock location langsung | Plugin native untuk Play Integrity/App Attest, root, mock location |
| Kecepatan rilis | Cepat untuk Android; iOS menambah proyek baru | Cepat untuk dua platform sekaligus |
| Kebutuhan tim | Tim Android (dan tim iOS bila iOS diminta) | Satu tim Dart + sedikit native Kotlin/Swift |
| Ekosistem & perawatan | Resmi Google, stabil, panjang | Matang, komunitas besar, rilis rutin |
| CI | Gradle + emulator/device farm | Gradle + Xcode; `flutter test` untuk logika |

Kesimpulan perbandingan:

- **Desain bukan pembeda.** Keduanya deklaratif dan mampu membuat UI rapi/interaktif seperti Gajihub. Yang menentukan konsistensi adalah design system (warna, jarak, tipografi, komponen).
- **Pembeda utama: dukungan iOS dan biaya perawatan jangka panjang.**
- **Pembeda teknis: siapa yang menulis pipeline kamera/wajah.** Di Kotlin semuanya native; di Flutter pipeline tetap harus native.

## Keputusan

**Pakai Flutter untuk aplikasi mobile Eraya HR**, dengan syarat wajib:

1. **Plugin kamera/wajah native sendiri** di `source/mobile/packages/face_attendance` (Kotlin untuk Android, Swift untuk iOS). Plugin menangani: CameraX/AVFoundation, deteksi wajah (ML Kit/Vision atau model yang dipilih), liveness tantangan gerak acak, anti-spoof, ekstraksi embedding, kualitas frame. Flutter hanya menerima hasil (embedding, skor, metadata) dan mengatur alur/UI.
2. **Tidak ada frame kamera menyeberang ke Dart** untuk diproses. Pratinjau kamera untuk pengguna boleh memakai platform view native.
3. **Keamanan perangkat di plugin native**: Play Integrity (Android), App Attest (iOS), deteksi root/jailbreak, tolak mock location, device binding; tidak ada log berisi wajah, embedding, token, atau GPS mentah.
4. **Antrean offline terenkripsi** untuk bukti presensi; unggah saat online dengan `Idempotency-Key`.
5. **Model wajah berlisensi komersial** (SFace/AuraFace Apache-2.0 atau lisensi lain) dibundel saat build; bukan unduh runtime.
6. **Design system bersama** (token warna, tipografi, spacing, komponen kartu/tombol/input) ditulis di Flutter agar tampilan konsisten seperti Gajihub.
7. **Rilis Android lebih dulu** untuk pilot RSU Banyumanik 2; iOS menyusul dari kode yang sama setelah plugin Swift diuji.

## Alasan

- Satu basis kode untuk Android dan iOS: layar presensi, riwayat, cuti, slip, notifikasi tidak ditulis dua kali.
- Rumah sakit hampir pasti memiliki pengguna iPhone (dokter, manajer, mitra). Dengan Kotlin, mereka tidak bisa presensi kecuali lewat tablet kios.
- Tim besar bisa mengisi fitur aplikasi tanpa menggandakan pekerjaan UI; kerumitan teknis (kamera/wajah) tetap terpusat di satu plugin native yang dirawat terpisah.
- Bagian yang menuntut kecepatan dan keamanan tetap native, jadi tidak ada kompromi pada inti presensi.
- Konsisten dengan `ADR 0001` dan `RENCANA-REPO-ERAYA-HR.md` (folder `source/mobile`, plugin `face_attendance`).

## Konsekuensi

- Perlu keahlian Dart di tim aplikasi, ditambah minimal satu orang Kotlin dan satu orang Swift untuk plugin.
- Build iOS butuh macOS/Xcode dan akun Apple Developer ($99/tahun); bisa ditunda sampai setelah pilot Android.
- Ukuran aplikasi bertambah sekitar 25–45 MB untuk model wajah.
- Plugin native harus punya uji sendiri (unit + uji perangkat nyata); bug kamera tidak bisa diuji lewat `flutter test` saja.
- Jika plugin native bermasalah pada performa (mis. latensi verifikasi > 2 detik di HP kelas bawah), perbaikan dilakukan di plugin, bukan di Dart.

## Kapan keputusan ini ditinjau ulang

Tinjau ulang (dan pindah ke Kotlin + Compose bila perlu) jika salah satu terjadi:

1. **iOS dipastikan tidak dibutuhkan** untuk 1–2 tahun ke depan dan prioritasnya efisiensi maksimal perangkat Android — Kotlin lebih sederhana dan paling ringan.
2. **Uji lapangan gagal**: verifikasi wajah tidak mencapai target < 2 detik di HP kelas menengah-bawah setelah optimasi plugin.
3. **Biaya perawatan plugin** (Kotlin + Swift) lebih besar dari manfaat satu kode, misalnya plugin Swift tidak terawat atau butuh rilis iOS terpisah yang sering tertunda.
4. **Kebutuhan native berat baru** muncul (mis. SDK vendor liveness yang hanya menyediakan SDK native Android/iOS dengan integrasi ketat).
5. Setelah pilot RSU Banyumanik 2 selesai dan data penggunaan nyata (perangkat, iOS vs Android, keluhan performa) tersedia.

Peninjauan mencatat hasil di ADR baru (mis. `0003-...`) dan memperbarui ADR ini statusnya menjadi *digantikan*.

## Rujukan

- `workspace/PRD-ERAYA-HR.md` §6.4 (Flutter vs Kotlin), §6.5 (pengenalan wajah)
- `workspace/PERBANDINGAN-OPSI-ABSENSI-WAJAH.md` §8 (spesifikasi opsi gratis, HP & tablet kios)
- `workspace/RENCANA-REPO-ERAYA-HR.md` §5 (struktur `source/mobile` + plugin `face_attendance`)
