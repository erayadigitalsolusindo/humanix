package attendance

import (
	"net"
	"net/http"
)

// remoteIP: RemoteAddr setelah middleware.RealIP (produksi wajib di belakang proxy yang menimpa X-Forwarded-For).
func remoteIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// punchIP: presensi offline (captured_at) dikirim dari jaringan lain saat online, jadi IP-nya tidak dicek.
func punchIP(in PunchInput) string {
	if in.CapturedAt != nil {
		return ""
	}
	return in.ClientIP
}
