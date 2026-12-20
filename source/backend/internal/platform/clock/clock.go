// Package clock: waktu di database selalu UTC; tampilan mengikuti zona perusahaan (bawaan Asia/Jakarta).
package clock

import "time"

// Now mengembalikan waktu sekarang dalam UTC.
func Now() time.Time { return time.Now().UTC() }

// Jakarta mengembalikan zona Asia/Jakarta (WIB). Fallback ke UTC+7 bila data zona tidak ada.
func Jakarta() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*60*60)
}

// DateIn mengembalikan tanggal lokal (YYYY-MM-DD) untuk t di zona loc.
func DateIn(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}
