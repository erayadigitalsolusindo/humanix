package payroll

import (
	"bytes"
	"testing"
)

func TestRenderReportPDF(t *testing.T) {
	header := []string{"periode", "nama", "upah", "total_karyawan"}
	rows := make([][]string, 0, 80)
	for i := 0; i < 80; i++ {
		rows = append(rows, []string{"2026-12", "Karyawan Contoh/Nama Panjang Sekali", "12500000", "1234500"})
	}
	data, err := reportPDFBytes("RS Contoh", "Rekap Iuran BPJS", "2026", header, rows, []int{2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || len(data) < 2000 {
		t.Fatalf("PDF laporan tidak valid (ukuran %d)", len(data))
	}
	empty, err := reportPDFBytes("", "Rekap Lembur", "", header, nil, nil)
	if err != nil || !bytes.HasPrefix(empty, []byte("%PDF-")) {
		t.Fatalf("PDF laporan kosong gagal: %v", err)
	}
	if got := reportColumnLabel("kes_perusahaan"); got != "Kes perusahaan" {
		t.Fatalf("label kolom = %q", got)
	}
	if got := reportColumnLabel("kolom_baru"); got != "Kolom baru" {
		t.Fatalf("label kolom fallback = %q", got)
	}
}
