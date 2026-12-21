# Rencana HR-PR-02 (S): periode gaji mingguan / 2 mingguan / per sekian hari

Status: **ditunda, rencana saja**. Hitung payroll saat ini terikat ke masa bulanan (`payroll_runs.period` = `YYYY-MM`), jadi menambah periode non-bulanan tanpa perencanaan berisiko merusak PPh 21, BPJS, dan rekonsiliasi Desember.

## Mengapa tidak dikerjakan langsung

| Bagian | Ketergantungan bulanan sekarang |
|---|---|
| `payroll_runs.period` | CHECK `^YYYY-MM$`, unik per (periode, jenis) |
| PPh 21 | TER PP 58/2023 dihitung atas **bruto sebulan** per masa pajak; masa Desember memakai Pasal 17 setahun (`ytd*` dari run final per bulan) |
| BPJS | iuran persen dari upah **sebulan**, batas upah bulanan, satu kali per bulan |
| Potongan alpa | hari kerja dan kehadiran dalam bulan (`periodBounds`) |
| Kasbon | cicilan per bulan |
| Lembur, reimbursement, insentif tracking | difilter per bulan kalender |
| A1, laporan, jurnal IAS | dikelompokkan per bulan (`substr(period,1,4)`, `months`) |

## Desain yang diusulkan

1. **Kolom periode baru** (migrasi baru): `payroll_runs.period_start date`, `period_end date`, `frequency text` (`monthly|weekly|biweekly|custom`). `period` tetap diisi `YYYY-MM` = **masa pajak** (bulan `period_end`), sehingga A1, laporan, dan jurnal IAS tidak berubah. Unik per (company, frequency, period_start).
2. **Karyawan**: `employees.pay_frequency` (default `monthly`) + komponen gaji bernilai per periode atau upah harian × hari kerja (pekerja harian/borongan).
3. **Hitung per run non-bulanan**: bruto, lembur, reimbursement, alpa memakai `period_start..period_end` (ganti `periodBounds` dengan rentang dari run).
4. **PPh 21 kumulatif per masa**: TER atas **total bruto sebulan** (semua run final dalam masa yang sama + run ini) dikurangi PPh yang sudah dipotong di run sebelumnya pada masa itu. Ini sama dengan cara PMK 168/2023 memperlakukan penghasilan yang dibayar lebih dari sekali sebulan, dan tidak mengubah `PPh21TER`.
5. **BPJS**: dihitung di run **terakhir** dalam bulan (yang `period_end` jatuh di akhir bulan atau run pertama yang melewati tanggal 1 bulan berikutnya), atas upah sebulan; run lain dalam bulan itu tanpa BPJS. Alternatif: dibagi rata, tapi batas upah jadi rumit.
6. **Kasbon**: cicilan per run = `monthly_deduction / jumlah run dalam bulan` (atau kolom baru `per_run_deduction`).
7. **Desember**: rekonsiliasi Pasal 17 di run terakhir masa Desember (logika `ytd*` diperluas ke beberapa run per bulan).
8. **Uji**: tabel kasus 4 run mingguan + 1 run bulanan dalam satu tahun harus menghasilkan PPh setahun dan A1 yang sama dengan skenario bulanan untuk total bruto yang sama.

## Perkiraan dampak berkas

- `internal/payroll/service.go` (`CreateRun`, `Calculate`, `periodBounds`), `calc.go` (PPh kumulatif per masa), `bpjs.go` (penentu run penanggung BPJS), `a1.go` (`months` = jumlah masa unik, bukan jumlah run), `reports.go`.
- Web `/payroll`: pilihan frekuensi + tanggal mulai/selesai; data karyawan: frekuensi gaji.
- Estimasi: 2–3 hari kerja termasuk uji regresi PPh/BPJS/A1.
