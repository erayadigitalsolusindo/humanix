package auth

import (
	"net/http"
	"strings"
	"time"

	"eraya-hr/backend/internal/platform/httpx"
)

// Web menyimpan refresh token di cookie yang tidak bisa dibaca skrip; di respons JSON token itu tidak ada.
// Web memintanya lewat header ini. Aplikasi mobile tidak mengirimnya dan tetap memakai token di body.
const webSessionHeader = "X-Web-Session"

// sameOriginOnly menolak POST/PUT/DELETE dari situs lain, karena peramban menyertakan cookie dengan sendirinya.
// Klien bukan peramban (mobile) tidak mengirim Origin maupun Sec-Fetch-Site, jadi selalu lolos.
func sameOriginOnly() func(http.Handler) http.Handler {
	p := http.NewCrossOriginProtection()
	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-033", "Permintaan dari situs lain ditolak.", nil)
	}))
	return p.Handler
}

// webCookie: tanpa Secure hanya bila WEB_BASE_URL memang http (dev), karena peramban tidak menyimpan awalan __Secure- di sana.
func (h *Handler) webCookie(value string, ttl time.Duration) *http.Cookie {
	c := &http.Cookie{Name: "eraya_hr_session", Value: value, Path: "/api/v1/auth", MaxAge: int(ttl.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if strings.HasPrefix(h.sso.webBaseURL, "https://") {
		c.Name, c.Secure = "__Secure-"+c.Name, true
	}
	if value == "" {
		c.MaxAge = -1
	}
	return c
}

// keepRefresh memindahkan refresh token dari respons ke cookie.
func (h *Handler) keepRefresh(w http.ResponseWriter, token *string) {
	http.SetCookie(w, h.webCookie(*token, h.svc.refreshTTL))
	*token = ""
}

// sessionToken memilih refresh token dari body, atau dari cookie bila body kosong. web = penggantinya harus kembali ke cookie.
func (h *Handler) sessionToken(r *http.Request, body string) (token string, web bool) {
	if body != "" {
		return body, r.Header.Get(webSessionHeader) != ""
	}
	if c, err := r.Cookie(h.webCookie("", 0).Name); err == nil {
		return c.Value, true
	}
	return "", false
}
