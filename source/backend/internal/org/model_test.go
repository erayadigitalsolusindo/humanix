package org

import (
	"slices"
	"testing"
	"time"
)

func TestWorkDays(t *testing.T) {
	sat := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	sun := sat.AddDate(0, 0, 1)
	if IsWorkday(nil, sat) || IsWorkday(nil, sun) || !IsWorkday(nil, sun.AddDate(0, 0, 1)) {
		t.Fatal("default harus Senin–Jumat")
	}
	if !IsWorkday([]int{6, 7}, sun) {
		t.Fatal("Minggu (7) harus hari kerja bila dipilih")
	}
	if got, ok := normalizeWorkDays([]int{6, 1, 6}); !ok || !slices.Equal(got, []int{1, 6}) {
		t.Fatalf("normalisasi = %v %v", got, ok)
	}
	if _, ok := normalizeWorkDays([]int{0}); ok {
		t.Fatal("0 harus ditolak")
	}
}
