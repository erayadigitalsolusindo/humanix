package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	sso *SSOService
}

func NewHandler(svc *Service, sso *SSOService) *Handler { return &Handler{svc: svc, sso: sso} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/auth", func(r chi.Router) {
		r.Use(sameOriginOnly())
		r.Post("/login", h.login)
		r.Post("/refresh", h.refresh)
		r.Post("/logout", h.logout)
		r.Get("/config", func(w http.ResponseWriter, _ *http.Request) {
			httpx.JSON(w, http.StatusOK, map[string]bool{"eraya_sso": h.sso.Enabled()})
		})
		r.Get("/sso/start", h.ssoStart)
		r.Get("/sso/callback", h.ssoCallback)
		r.Post("/verify-email", h.verifyEmail)
		r.Group(func(r chi.Router) {
			r.Use(h.svc.Authenticate)
			r.Get("/me", h.me)
			r.Put("/profile", h.updateProfile)
			r.Put("/password", h.changePassword)
			r.Put("/pin", h.setPIN)
			r.Post("/pin/verify", h.verifyPIN)
			r.Put("/idle", h.setIdle)
			r.Post("/email-change", h.requestEmailChange)
			r.Post("/email-change/confirm", h.confirmEmailChange)
			r.Post("/switch-company", h.switchCompany)
			r.Get("/sessions", h.listSessions)
			r.Delete("/sessions/{id}", h.revokeSession)
			r.Post("/verify-email/send", h.sendVerification)
			r.Post("/mfa/setup", h.mfaSetup)
			r.Post("/mfa/enable", h.mfaToggle(true))
			r.Post("/mfa/disable", h.mfaToggle(false))
		})
	})
}

// ssoStart mengarahkan browser ke Eraya SSO (authorization code + PKCE).
func (h *Handler) ssoStart(w http.ResponseWriter, r *http.Request) {
	if !h.sso.Enabled() {
		httpx.Error(w, http.StatusServiceUnavailable, "HR-AUTH-010", "Eraya SSO belum dikonfigurasi di server.", nil)
		return
	}
	disc, err := h.sso.discover(r.Context())
	if err != nil {
		slog.Error("sso discovery", "err", err)
		httpx.Error(w, http.StatusFailedDependency, "HR-AUTH-011", "Gagal menghubungi Eraya SSO.", nil)
		return
	}
	verifier, err := crypto.RandomToken(32)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	state, err := crypto.RandomToken(16)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	nonce, err := crypto.RandomToken(16)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	cookieVal, err := h.sso.signState(ssoState{
		State:    state,
		Nonce:    nonce,
		Verifier: verifier,
		Redirect: sanitizeRedirect(r.URL.Query().Get("redirect")),
		Exp:      time.Now().Add(ssoStateTTL).Unix(),
	})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     ssoCookie,
		Value:    cookieVal,
		Path:     "/api/v1/auth/sso",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   len(h.sso.cfg.RedirectURI) >= 8 && h.sso.cfg.RedirectURI[:8] == "https://",
		MaxAge:   int(ssoStateTTL.Seconds()),
	})
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {h.sso.cfg.ClientID},
		"redirect_uri":          {h.sso.cfg.RedirectURI},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {pkceChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, disc.AuthorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

// ssoCallback menukar kode, memverifikasi id_token, lalu mengarahkan ke web dengan sesi di cookie; token tidak pernah ada di URL.
func (h *Handler) ssoCallback(w http.ResponseWriter, r *http.Request) {
	q := url.Values{}
	fail := func(code string) {
		q.Set("sso_error", code)
		http.Redirect(w, r, h.sso.webBaseURL+"/login?"+q.Encode(), http.StatusFound)
	}
	cookie, err := r.Cookie(ssoCookie)
	if err != nil {
		fail("state")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: ssoCookie, Value: "", Path: "/api/v1/auth/sso", MaxAge: -1, HttpOnly: true})
	st, err := h.sso.verifyState(cookie.Value)
	if err != nil || r.URL.Query().Get("state") != st.State {
		fail("state")
		return
	}
	// Login yang gagal tetap membawa next, agar masuk dengan sandi sesudahnya kembali ke tujuan semula.
	if u, err := url.Parse(st.Redirect); err == nil && u.Query().Has("next") {
		q.Set("next", u.Query().Get("next"))
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("denied")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		fail("code")
		return
	}
	disc, err := h.sso.discover(r.Context())
	if err != nil {
		fail("discovery")
		return
	}
	tr, err := h.sso.exchange(r.Context(), disc, code, st.Verifier)
	if err != nil {
		slog.Warn("sso exchange", "err", err)
		fail("exchange")
		return
	}
	issuer := disc.Issuer
	if issuer == "" {
		issuer = h.sso.cfg.Issuer
	}
	claims, err := h.sso.parseIDToken(tr.IDToken, issuer, st.Nonce)
	if err != nil {
		slog.Warn("sso id_token", "err", err)
		fail("token")
		return
	}
	pair, err := h.svc.LoginSSO(r.Context(), issuer, claims.Sub, claims.Email, claims.Name)
	if errors.Is(err, ErrSSOEmailRequired) {
		fail("email")
		return
	}
	if errors.Is(err, ErrEmailUnverified) {
		fail("unverified")
		return
	}
	if errors.Is(err, ErrSSODisabled) {
		fail("disabled")
		return
	}
	if errors.Is(err, ErrNoApp) {
		fail("no_app")
		return
	}
	if err != nil {
		slog.Error("sso login", "err", err)
		fail("server")
		return
	}
	h.keepRefresh(w, &pair.RefreshToken)
	http.Redirect(w, r, h.sso.webBaseURL+st.Redirect, http.StatusFound)
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	items, err := h.svc.ListSessions(r.Context(), p.AccountID, p.SessionID)
	if err != nil {
		slog.Error("sessions", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) revokeSession(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id sesi tidak valid.", nil)
		return
	}
	if err := h.svc.RevokeSession(r.Context(), p.AccountID, id); errors.Is(err, ErrInvalidSession) {
		httpx.Error(w, http.StatusNotFound, "HR-AUTH-006", "Sesi tidak ditemukan.", nil)
		return
	} else if err != nil {
		slog.Error("revoke session", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type loginInput struct {
	Email    string `json:"email"` // email atau username
	Username string `json:"username"`
	Password string `json:"password"`
	// TOTP: kode 6 digit aplikasi autentikator, wajib bila MFA akun aktif (HR-AUTH-015).
	TOTP string `json:"totp"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in loginInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if in.Email == "" {
		in.Email = in.Username
	}
	if in.Email == "" || in.Password == "" {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "Email/username dan kata sandi wajib diisi.", nil)
		return
	}
	ip := clientIP(r)
	var pair TokenPair
	err := h.svc.checkLoginIP(r.Context(), ip)
	if err == nil {
		pair, err = h.svc.LoginChannel(r.Context(), in.Email, in.Password, in.TOTP, ChannelOf(r))
	}
	var limit *LoginLimitError
	if errors.As(err, &limit) {
		writeLoginLimit(w, limit)
		return
	}
	if errors.Is(err, ErrBadCredentials) {
		_, _ = h.svc.hitLogin(r.Context(), loginIPKey(ip), loginMaxIP)
		msg := "Kombinasi autentikasi salah."
		var bad *BadLoginError
		if errors.As(err, &bad) && bad.Left == 0 {
			writeLoginLimit(w, &LoginLimitError{RetryAfter: loginWindow})
			return
		} else if bad != nil && bad.Left > 0 {
			msg += fmt.Sprintf(" %dx lagi akun Anda akan dikunci selama %d menit.", bad.Left, int(loginWindow.Minutes()))
		}
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-005", msg, nil)
		return
	}
	if errors.Is(err, ErrChannel) {
		writeChannelErr(w, ChannelOf(r))
		return
	}
	if errors.Is(err, ErrNoApp) {
		writeNoApp(w)
		return
	}
	if errors.Is(err, ErrMFARequired) {
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-015", "Masukkan kode 6 digit dari aplikasi autentikator.", map[string]any{"mfa_required": true})
		return
	}
	if writeMFAErr(w, err) {
		return
	}
	if err != nil {
		slog.Error("login", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	if r.Header.Get(webSessionHeader) != "" {
		h.keepRefresh(w, &pair.RefreshToken)
	}
	httpx.JSON(w, http.StatusOK, pair)
}

type refreshInput struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var in refreshInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	token, web := h.sessionToken(r, in.RefreshToken)
	res, err := h.svc.Refresh(r.Context(), token)
	if errors.Is(err, ErrInvalidSession) {
		// Cookie sengaja tidak dihapus di sini: tab lain mungkin baru saja menggantinya dengan yang berlaku.
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-002", "Sesi tidak valid atau kedaluwarsa. Silakan masuk lagi.", nil)
		return
	}
	if err != nil {
		slog.Error("refresh", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	if web {
		h.keepRefresh(w, &res.RefreshToken)
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var in struct {
		refreshInput
		Idle bool `json:"idle"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	token, web := h.sessionToken(r, in.RefreshToken)
	if web {
		http.SetCookie(w, h.webCookie("", 0))
	}
	if err := h.svc.Logout(r.Context(), token, in.Idle); err != nil {
		slog.Error("logout", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	acc, err := h.svc.AccountByID(r.Context(), p.AccountID)
	if errors.Is(err, ErrBadCredentials) {
		httpx.Error(w, http.StatusNotFound, "HR-AUTH-006", "Akun tidak ditemukan.", nil)
		return
	}
	if err != nil {
		slog.Error("me", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	var companyID *uuid.UUID
	if p.CompanyID != uuid.Nil {
		cid := p.CompanyID
		companyID = &cid
	}
	sec, err := h.svc.Security(r.Context(), p.AccountID)
	if err != nil {
		slog.Error("me security", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	companies, err := h.svc.myCompanies(r.Context(), p.AccountID)
	if err != nil {
		slog.Error("me companies", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	roleLabel, err := h.svc.roleLabel(r.Context(), p)
	if err != nil {
		slog.Error("me role", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	iasOn, err := h.svc.iasEnabled(r.Context(), p.CompanyID)
	if err != nil {
		slog.Error("me ias", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	apps, iasURL := p.Apps, ""
	if apps == nil {
		apps = []string{}
	}
	if slices.Contains(apps, AppIAS) {
		iasURL = h.svc.iasWebURL
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"apps":        apps,
		"ias_enabled": iasOn,
		"ias_web_url": iasURL,
		"ias_sso":     iasURL != "" && h.svc.iasSSO,
		"companies":   companies,
		"account":     acc,
		"security":    sec,
		"company_id":  companyID,
		"role":        p.Role,
		"role_label":  roleLabel,
		"permissions": p.PermStrings(),
	})
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in ProfileInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	acc, err := h.svc.UpdateProfile(r.Context(), p.AccountID, in)
	if err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in PasswordInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.ChangePassword(r.Context(), p, in); err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) requestEmailChange(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in EmailChangeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.RequestEmailChange(r.Context(), p.AccountID, in); err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "sent", "expires_in": int(emailCodeTTL.Seconds())})
}

type confirmEmailInput struct {
	Code string `json:"code"`
}

func (h *Handler) confirmEmailChange(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in confirmEmailInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	acc, err := h.svc.ConfirmEmailChange(r.Context(), p.AccountID, in.Code)
	if err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}

func writeProfileErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrWrongPassword):
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-007", "Kata sandi saat ini salah.", nil)
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "HR-AUTH-008", "Email sudah dipakai akun lain.", nil)
	case errors.Is(err, ErrMailDisabled):
		httpx.Error(w, http.StatusServiceUnavailable, "HR-AUTH-009", "Pengiriman email belum dikonfigurasi di server.", nil)
	case errors.Is(err, ErrTooSoon):
		httpx.Error(w, http.StatusTooManyRequests, "HR-AUTH-012", "Tunggu 1 menit sebelum meminta kode lagi.", nil)
	case errors.Is(err, ErrCodeInvalid):
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-013", "Kode verifikasi salah atau kedaluwarsa.", nil)
	case errors.Is(err, ErrMailFailed):
		httpx.Error(w, http.StatusFailedDependency, "HR-AUTH-014", "Gagal mengirim email verifikasi. Coba lagi nanti.", nil)
	case errors.Is(err, ErrBadCredentials):
		httpx.Error(w, http.StatusNotFound, "HR-AUTH-006", "Akun tidak ditemukan.", nil)
	case errors.Is(err, ErrPINInvalid): // bukan 401: web menganggap 401 sebagai sesi habis
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-030", "PIN salah.", nil)
	case errors.Is(err, ErrPINNotSet):
		httpx.Error(w, http.StatusConflict, "HR-AUTH-031", "PIN belum dibuat.", nil)
	case errors.Is(err, ErrPINLocked):
		httpx.Error(w, http.StatusTooManyRequests, "HR-AUTH-032", "Terlalu banyak PIN salah. Coba lagi 15 menit lagi, atau keluar lalu masuk dengan kata sandi.", nil)
	default:
		slog.Error("profile", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

type switchInput struct {
	CompanyID string `json:"company_id"`
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in switchInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	cid, err := uuid.Parse(in.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "company_id tidak valid.", nil)
		return
	}
	access, err := h.svc.SwitchCompany(r.Context(), p, cid, ChannelOf(r))
	if errors.Is(err, ErrNoAccess) {
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-003", "Anda bukan anggota perusahaan ini.", nil)
		return
	}
	if errors.Is(err, ErrNoApp) {
		writeNoApp(w)
		return
	}
	if errors.Is(err, ErrChannel) {
		writeChannelErr(w, ChannelOf(r))
		return
	}
	if errors.Is(err, ErrInvalidSession) {
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-002", "Sesi tidak valid atau kedaluwarsa. Silakan masuk lagi.", nil)
		return
	}
	if err != nil {
		slog.Error("switch company", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   int(h.svc.accessTTL.Seconds()),
		"company_id":   cid,
	})
}

// writeMFAErr memetakan galat MFA/verifikasi; false bila bukan galat jenis itu.
func writeMFAErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrMFAInvalid):
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-016", "Kode autentikator salah atau sudah dipakai.", nil)
	case errors.Is(err, ErrMFALocked):
		httpx.Error(w, http.StatusTooManyRequests, "HR-AUTH-017", "Terlalu banyak kode salah. Coba lagi 15 menit lagi.", nil)
	case errors.Is(err, ErrMFAState):
		httpx.Error(w, http.StatusConflict, "HR-AUTH-018", "Status MFA tidak sesuai (mulai penyiapan dulu, atau MFA sudah aktif).", nil)
	case errors.Is(err, ErrVerifyInvalid):
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-019", "Tautan verifikasi tidak valid atau kedaluwarsa.", nil)
	default:
		return false
	}
	return true
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), in.Token); err != nil {
		if !writeMFAErr(w, err) {
			writeProfileErr(w, err)
		}
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (h *Handler) sendVerification(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	if err := h.svc.SendEmailVerification(r.Context(), p.AccountID); err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func (h *Handler) mfaSetup(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	res, err := h.svc.SetupMFA(r.Context(), p.AccountID)
	if err != nil {
		if !writeMFAErr(w, err) {
			writeProfileErr(w, err)
		}
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) mfaToggle(enable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := From(r.Context())
		var in struct {
			Code string `json:"code"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
			return
		}
		var err error
		if enable {
			err = h.svc.EnableMFA(r.Context(), p.AccountID, in.Code)
		} else {
			err = h.svc.DisableMFA(r.Context(), p.AccountID, in.Code)
		}
		if err != nil {
			if !writeMFAErr(w, err) {
				writeProfileErr(w, err)
			}
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]bool{"mfa_enabled": enable})
	}
}
