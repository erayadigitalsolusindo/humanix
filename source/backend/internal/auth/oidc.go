package auth

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/httpx"
)

// Server OIDC: HR menjadi tempat login untuk IAS (authorization code + PKCE S256, client_secret_post).
// Klien hanya satu dan ditulis di konfigurasi; tabel klien dibuat saat ada aplikasi ketiga.

// PlaceholderDomain: akun karyawan tanpa email memakai email semu <username>@tanpa-email.invalid
// (kolom accounts.email wajib); domain .invalid tidak pernah bisa menerima email.
const PlaceholderDomain = "@tanpa-email.invalid"

const (
	oidcPath       = "/api/oidc"
	oidcClientID   = "ias"
	oidcCodeTTL    = 60 * time.Second
	oidcIDTokenTTL = 5 * time.Minute
	oidcMinSecret  = 32
)

var (
	errOIDCNoIAS      = errors.New("akun tidak punya akses IAS")
	errOIDCUnverified = errors.New("email akun belum terverifikasi")
	errOIDCDisabled   = errors.New("akun dinonaktifkan")
	errOIDCCode       = errors.New("kode tidak dikenal, kedaluwarsa, atau sudah dipakai")

	// S256 selalu 32 byte = 43 karakter base64url; verifier 43–128 karakter (RFC 7636).
	pkceChallengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	pkceVerifierRe  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// OIDCConfig: IASWebURL, ClientSecret, atau SigningKey kosong = server OIDC mati.
type OIDCConfig struct {
	WebBaseURL   string
	IASWebURL    string
	ClientSecret string
	SigningKey   string // PEM kunci privat RSA ≥ 2048 bit, di-base64 agar muat satu baris env
}

// OIDCIssuer: alamat issuer server OIDC HR; IAS memakainya sebagai SSO_ISSUER.
func OIDCIssuer(webBaseURL string) string { return strings.TrimRight(webBaseURL, "/") + oidcPath }

type OIDC struct {
	svc           *Service
	rdb           *redis.Client
	webBaseURL    string
	issuer        string
	redirectURI   string
	postLogoutURI string
	secretHash    [32]byte
	key           *rsa.PrivateKey // nil = fitur mati
	kid           string
}

// NewOIDC memeriksa konfigurasi; kunci atau secret yang terisi tetapi rusak = galat agar API gagal start.
func NewOIDC(svc *Service, rdb *redis.Client, cfg OIDCConfig) (*OIDC, error) {
	web, ias := strings.TrimRight(cfg.WebBaseURL, "/"), strings.TrimRight(cfg.IASWebURL, "/")
	o := &OIDC{
		svc: svc, rdb: rdb, webBaseURL: web, issuer: OIDCIssuer(web),
		redirectURI: ias + "/auth/eraya/callback", postLogoutURI: ias + "/login",
		secretHash: sha256.Sum256([]byte(cfg.ClientSecret)),
	}
	if cfg.ClientSecret != "" && len(cfg.ClientSecret) < oidcMinSecret {
		return nil, fmt.Errorf("IAS_SSO_CLIENT_SECRET must be at least %d characters (openssl rand -hex 32)", oidcMinSecret)
	}
	if cfg.SigningKey == "" {
		return o, nil
	}
	key, err := parseSigningKey(cfg.SigningKey)
	if err != nil {
		return nil, fmt.Errorf("OIDC_SIGNING_KEY must be a base64-encoded PEM RSA private key of at least 2048 bits: %w", err)
	}
	if ias == "" || cfg.ClientSecret == "" {
		return o, nil
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(pub)
	o.key, o.kid = key, base64.RawURLEncoding.EncodeToString(sum[:])
	return o, nil
}

func parseSigningKey(raw string) (*rsa.PrivateKey, error) {
	pem, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, errors.New("not valid base64")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		return nil, err
	}
	if key.N.BitLen() < 2048 {
		return nil, fmt.Errorf("key is only %d bits", key.N.BitLen())
	}
	return key, nil
}

// Enabled benar bila IAS_WEB_URL, IAS_SSO_CLIENT_SECRET, dan OIDC_SIGNING_KEY terisi.
func (o *OIDC) Enabled() bool { return o.key != nil }

func (o *OIDC) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !o.Enabled() {
					httpx.Error(w, http.StatusServiceUnavailable, "HR-AUTH-023", "Masuk ke IAS lewat Eraya HR belum diatur di server. Hubungi admin.", nil)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.With(o.svc.Authenticate).Post("/api/v1/auth/oidc/authorize", o.authorize)
		r.Get(oidcPath+"/.well-known/openid-configuration", o.discovery)
		r.Get(oidcPath+"/jwks", o.jwks)
		r.Post(oidcPath+"/token", o.token)
		r.Get(oidcPath+"/oauth/logout", o.logout)
	})
}

func (o *OIDC) discovery(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{
		"issuer":                                o.issuer,
		"authorization_endpoint":                o.webBaseURL + "/sso/authorize",
		"token_endpoint":                        o.issuer + "/token",
		"jwks_uri":                              o.issuer + "/jwks",
		"end_session_endpoint":                  o.issuer + "/oauth/logout",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post"},
		"code_challenge_methods_supported":      []string{"S256"},
		"claims_supported":                      []string{"iss", "sub", "aud", "exp", "iat", "nonce", "sid", "email", "email_verified", "name", "hr_company"},
	})
}

func (o *OIDC) jwks(w http.ResponseWriter, _ *http.Request) {
	b64 := base64.RawURLEncoding.EncodeToString
	httpx.JSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": o.kid,
		"n": b64(o.key.N.Bytes()), "e": b64(big.NewInt(int64(o.key.E)).Bytes()),
	}}})
}

// oidcCode adalah isi kode di Redis; semua yang diikat ke kode diperiksa ulang saat ditukar.
type oidcCode struct {
	ClientID    string    `json:"client_id"`
	RedirectURI string    `json:"redirect_uri"`
	Challenge   string    `json:"challenge"`
	Nonce       string    `json:"nonce"`
	AccountID   uuid.UUID `json:"account_id"`
	SessionID   uuid.UUID `json:"session_id"`
	CompanyID   uuid.UUID `json:"company_id"`
}

func oidcCodeKey(code string) string { return "hr:oidc-code:" + crypto.HashToken(code) }

type oidcUser struct {
	Email, Name string
	CompanyID   uuid.UUID // perusahaan yang memberi akses ias
}

// oidcUser memeriksa akun aktif, sesi belum dicabut/kedaluwarsa, akses ias, dan email terverifikasi. Perusahaan
// companyID didahulukan; bila tidak punya ias dipakai perusahaan lain yang punya.
func (s *Service) oidcUser(ctx context.Context, accountID, sessionID, companyID uuid.UUID) (oidcUser, error) {
	var u oidcUser
	var active, verified, session bool
	var cid *uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT a.email, a.name, a.status = 'active',
			a.email_verified_at IS NOT NULL OR lower(a.email) LIKE '%' || $4,
			EXISTS (SELECT 1 FROM auth_sessions x WHERE x.id = $2 AND x.account_id = a.id AND x.revoked_at IS NULL AND x.expires_at > $5),
			(SELECT cm.company_id FROM company_members cm WHERE cm.account_id = a.id AND 'ias' = ANY(cm.apps)
				ORDER BY cm.company_id = $3 DESC, cm.created_at, cm.company_id LIMIT 1)
		FROM accounts a WHERE a.id = $1`, accountID, sessionID, companyID, PlaceholderDomain, s.now()).
		Scan(&u.Email, &u.Name, &active, &verified, &session, &cid)
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && !session:
		return oidcUser{}, ErrInvalidSession
	case err != nil:
		return oidcUser{}, err
	case !active:
		return oidcUser{}, errOIDCDisabled
	case cid == nil:
		return oidcUser{}, errOIDCNoIAS
	case !verified:
		return oidcUser{}, errOIDCUnverified
	}
	u.CompanyID = *cid
	return u, nil
}

type authorizeInput struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	ResponseType        string `json:"response_type"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
}

// authorize dipanggil halaman /sso/authorize. Penolakan selalu dijawab JSON, tidak pernah diarahkan ke klien.
func (o *OIDC) authorize(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in authorizeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if in.ClientID != oidcClientID || in.RedirectURI != o.redirectURI {
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-024", "Aplikasi atau alamat kembali tidak terdaftar di Eraya HR. Hubungi admin.", nil)
		return
	}
	if in.ResponseType != "code" || !slices.Contains(strings.Fields(in.Scope), "openid") ||
		in.CodeChallengeMethod != "S256" || !pkceChallengeRe.MatchString(in.CodeChallenge) || len(in.Nonce) > 512 {
		httpx.Error(w, http.StatusBadRequest, "HR-AUTH-025", "Permintaan masuk dari aplikasi tidak lengkap atau tidak didukung. Ulangi dari aplikasi asal.", nil)
		return
	}
	u, err := o.svc.oidcUser(r.Context(), p.AccountID, p.SessionID, p.CompanyID)
	switch {
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-002", "Sesi tidak valid atau kedaluwarsa. Silakan masuk lagi.", nil)
		return
	case errors.Is(err, errOIDCDisabled):
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-026", "Akun Anda dinonaktifkan. Hubungi admin HR.", nil)
		return
	case errors.Is(err, errOIDCNoIAS):
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-027", "Akun Anda belum punya akses IAS. Minta admin HR mencentang IAS di menu Anggota.", nil)
		return
	case errors.Is(err, errOIDCUnverified):
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-028", "Email akun Anda belum diverifikasi. Kirim tautan verifikasi ke email Anda, atau minta admin HR memverifikasinya di menu Anggota.", nil)
		return
	case err != nil:
		slog.Error("oidc authorize", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	code, err := crypto.RandomToken(32)
	if err == nil {
		raw, _ := json.Marshal(oidcCode{ClientID: in.ClientID, RedirectURI: in.RedirectURI, Challenge: in.CodeChallenge,
			Nonce: in.Nonce, AccountID: p.AccountID, SessionID: p.SessionID, CompanyID: u.CompanyID})
		err = o.rdb.Set(r.Context(), oidcCodeKey(code), raw, oidcCodeTTL).Err()
	}
	if err != nil {
		slog.Error("oidc authorize", "err", err)
		httpx.Error(w, http.StatusServiceUnavailable, "HR-AUTH-029", "Layanan masuk sedang terganggu. Coba lagi sebentar.", nil)
		return
	}
	q := url.Values{"code": {code}}
	if in.State != "" {
		q.Set("state", in.State)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]string{"redirect_to": o.redirectURI + "?" + q.Encode()})
}

// token menukar kode dengan id_token. Galat memakai format OAuth 2.0 (RFC 6749 5.2), bukan amplop HR.
func (o *OIDC) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(status int, code, desc string) {
		httpx.JSON(w, status, map[string]string{"error": code, "error_description": desc})
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		fail(http.StatusBadRequest, "invalid_request", "body harus application/x-www-form-urlencoded")
		return
	}
	f := r.PostForm
	// Klien diperiksa sebelum kode disentuh agar pihak lain tidak bisa menghanguskan kode.
	secret := sha256.Sum256([]byte(f.Get("client_secret")))
	if f.Get("client_id") != oidcClientID || subtle.ConstantTimeCompare(secret[:], o.secretHash[:]) != 1 {
		fail(http.StatusUnauthorized, "invalid_client", "client_id atau client_secret salah")
		return
	}
	if f.Get("grant_type") != "authorization_code" {
		fail(http.StatusBadRequest, "unsupported_grant_type", "hanya authorization_code")
		return
	}
	res, err := o.exchange(r.Context(), f.Get("code"), f.Get("redirect_uri"), f.Get("code_verifier"))
	switch {
	case errors.Is(err, errOIDCCode), errors.Is(err, ErrInvalidSession), errors.Is(err, errOIDCDisabled),
		errors.Is(err, errOIDCNoIAS), errors.Is(err, errOIDCUnverified):
		fail(http.StatusBadRequest, "invalid_grant", err.Error())
	case err != nil:
		slog.Error("oidc token", "err", err)
		fail(http.StatusServiceUnavailable, "temporarily_unavailable", "layanan sedang terganggu")
	default:
		httpx.JSON(w, http.StatusOK, res)
	}
}

type idTokenClaims struct {
	Nonce         string `json:"nonce,omitempty"`
	SID           string `json:"sid"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	HRCompany     string `json:"hr_company"` // perusahaan aktif di HR; IAS membuka perusahaan yang tertaut dengannya
	jwt.RegisteredClaims
}

func (o *OIDC) exchange(ctx context.Context, code, redirectURI, verifier string) (map[string]any, error) {
	// GETDEL atomik: dari beberapa penukaran serentak hanya satu yang mendapat isinya. Kode hangus walau cek berikutnya gagal.
	raw, err := o.rdb.GetDel(ctx, oidcCodeKey(code)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, errOIDCCode
	}
	if err != nil {
		return nil, err
	}
	var c oidcCode
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.ClientID != oidcClientID || c.RedirectURI != redirectURI || !pkceVerifierRe.MatchString(verifier) ||
		subtle.ConstantTimeCompare([]byte(pkceChallenge(verifier)), []byte(c.Challenge)) != 1 {
		return nil, errOIDCCode
	}
	u, err := o.svc.oidcUser(ctx, c.AccountID, c.SessionID, c.CompanyID)
	if err != nil {
		return nil, err
	}
	if u.CompanyID != c.CompanyID {
		return nil, errOIDCNoIAS
	}
	// Atomik terhadap logout: sesi yang sudah dicabut tidak mendapat token, dan sesi yang dicabut setelah ini sudah bertanda
	// sehingga IAS diberi tahu.
	now := o.svc.now()
	tag, err := o.svc.pool.Exec(ctx, `UPDATE auth_sessions SET ias_company_id = $2 WHERE id = $1 AND revoked_at IS NULL AND expires_at > $3`, c.SessionID, u.CompanyID, now)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrInvalidSession
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, idTokenClaims{
		Nonce: c.Nonce, SID: c.SessionID.String(), Email: u.Email, EmailVerified: true, Name: u.Name, HRCompany: u.CompanyID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: o.issuer, Subject: c.AccountID.String(), Audience: jwt.ClaimStrings{c.ClientID},
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(oidcIDTokenTTL)),
		},
	})
	tok.Header["kid"] = o.kid
	idToken, err := tok.SignedString(o.key)
	if err != nil {
		return nil, err
	}
	// Pustaka klien mewajibkan access_token; nilainya acak dan tidak disimpan, jadi tidak berlaku di mana pun.
	access, err := crypto.RandomToken(32)
	if err != nil {
		return nil, err
	}
	return map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": int(oidcIDTokenTTL.Seconds()), "id_token": idToken}, nil
}

// logout dipanggil dua kali: dari IAS (arahkan ke /sso/logout, karena token HR ada di localStorage halaman web),
// lalu dari halaman itu dengan done=1 untuk kembali ke klien. Alamat tujuan hanya diputuskan di sini.
func (o *OIDC) logout(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	known := q.Get("post_logout_redirect_uri") == o.postLogoutURI
	to := o.webBaseURL + "/login"
	switch {
	case q.Get("done") != "1" && known:
		to = o.webBaseURL + "/sso/logout?" + url.Values{"post_logout_redirect_uri": {o.postLogoutURI}}.Encode()
	case q.Get("done") != "1":
		to = o.webBaseURL + "/sso/logout"
	case known:
		to = o.postLogoutURI
	}
	http.Redirect(w, r, to, http.StatusFound)
}
