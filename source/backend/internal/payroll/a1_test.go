package payroll

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
)

func TestA1Totals(t *testing.T) {
	id := uuid.New()
	// Bruto setahun 120jt, TK/0: biaya jabatan 6jt (cap), neto 114jt, PKP 60jt, PPh terutang 3jt.
	s := a1FromTotals(id, "Karyawan A", "3201010101010001", "01.234.567.8-901.000", "TK/0", 12, 120_000_000, 0, 0, 3_000_000, 117_000_000)
	if s.BiayaJabatan != 6_000_000 || s.Net != 114_000_000 || s.PKP != 60_000_000 || s.PPhTerutang != 3_000_000 {
		t.Fatalf("A1 salah: %+v", s)
	}
	if s.Number != "" {
		t.Fatalf("nomor awal harus kosong")
	}
	// Bruto kecil di bawah PTKP: PKP 0 dan PPh terutang 0; kelebihan potong tetap terlihat.
	small := a1FromTotals(id, "Karyawan B", "", "", "", 6, 30_000_000, 0, 0, 0, 30_000_000)
	if small.PTKPStatus != "TK/0" || small.PKP != 0 || small.PPhTerutang != 0 {
		t.Fatalf("A1 bruto kecil salah: %+v", small)
	}
	if got := selisihLabel(-100); got != "lebih potong" {
		t.Fatalf("selisih negatif = %q", got)
	}
	if got := selisihLabel(100); got != "kurang potong" {
		t.Fatalf("selisih positif = %q", got)
	}
	if got := selisihLabel(0); got != "pas" {
		t.Fatalf("selisih nol = %q", got)
	}
}

func TestRenderA1PDF(t *testing.T) {
	s := a1FromTotals(uuid.New(), "Siti/Nur'Aini", "3201010101010001", "01.234.567.8-901.000", "K/1", 12, 120_000_000, 0, 0, 3_000_000, 117_000_000)
	s.Number = "A1/2026/001"
	data, err := renderA1PDF("RS Contoh", "01.234.567.8-901.000", "2026", s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || len(data) < 1000 {
		t.Fatalf("PDF A1 tidak valid (ukuran %d)", len(data))
	}
}
