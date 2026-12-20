// Package validate: validasi input sederhana dengan peta galat per field.
package validate

import (
	"net/mail"
	"strings"
)

// Errors mengumpulkan galat per field untuk bagian "details" pada respons galat.
type Errors map[string]string

// Add mencatat galat pertama untuk sebuah field.
func (e Errors) Add(field, msg string) {
	if _, exists := e[field]; !exists {
		e[field] = msg
	}
}

// OK benar bila tidak ada galat.
func (e Errors) OK() bool { return len(e) == 0 }

// Email benar bila s adalah alamat email yang valid.
func Email(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && strings.Contains(s, "@")
}

// Required mencatat galat bila nilai kosong setelah trim.
func Required(e Errors, field, value string) {
	if strings.TrimSpace(value) == "" {
		e.Add(field, "wajib diisi")
	}
}

// MaxLen mencatat galat bila nilai lebih panjang dari max karakter.
func MaxLen(e Errors, field, value string, max int) {
	if len([]rune(value)) > max {
		e.Add(field, "terlalu panjang")
	}
}
