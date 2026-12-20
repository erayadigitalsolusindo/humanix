// Package money: uang selalu disimpan sebagai int64 rupiah (tanpa sen).
package money

import (
	"errors"
	"strconv"
	"strings"
)

// Format menampilkan rupiah dengan pemisah titik: 1234567 -> "Rp 1.234.567".
func Format(amount int64) string {
	neg := amount < 0
	var u uint64
	if neg {
		u = uint64(-(amount + 1)) + 1 // aman untuk MinInt64
	} else {
		u = uint64(amount)
	}
	s := strconv.FormatUint(u, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString("Rp ")
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Parse membaca rupiah dari teks pengguna: "Rp 1.234.567", "1.234.567", "-5000".
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "Rp")
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, errors.New("nilai rupiah kosong")
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, errors.New("nilai rupiah tidak valid")
	}
	return v, nil
}
