// Package auth: login akun lokal, sesi token (akses JWT + refresh opaque), dan middleware autentikasi.
package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/rbac"
)

const tokenIssuer = "eraya_hr"

var (
	ErrBadCredentials = errors.New("email atau kata sandi salah")
	ErrInvalidSession = errors.New("sesi tidak valid atau kedaluwarsa")
	ErrNoAccess       = errors.New("tidak punya akses ke perusahaan ini")
	ErrChannel        = errors.New("peran tidak diizinkan memakai aplikasi ini")
)

// Kanal klien: mobile dikenali dari header X-Device-ID (dikirim aplikasi mobile di semua permintaan).
const (
	ChannelWeb    = "web"
	ChannelMobile = "mobile"
)

// ChannelOf menentukan kanal permintaan untuk izin web:view / mobile:view.
func ChannelOf(r *http.Request) string {
	if normalizeDeviceID(r.Header.Get("X-Device-ID")) != "" {
		return ChannelMobile
	}
	return ChannelWeb
}

// accountByLoginSQL mencari akun lewat email (berisi @) atau username.
const accountByLoginSQL = `SELECT id, name, email, password_hash, status, totp_enabled_at IS NOT NULL FROM accounts
	WHERE lower(email) = $1 OR username = $1`

type Service struct {
	pool       *pgxpool.Pool
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
	rdb        *redis.Client // kode verifikasi ganti email; nil = fitur nonaktif
	mail       Mailer
	webBaseURL string // dasar tautan email verifikasi
	iasOn      bool   // server disiapkan untuk IAS; lihat iasEnabled
	iasWebURL  string // alamat web IAS untuk portal; kosong = belum diatur
	iasSSO     bool   // server OIDC HR aktif: IAS dibuka tanpa login ulang
	iasPush    func(ctx context.Context, companyID, accountID uuid.UUID)
}

func New(pool *pgxpool.Pool, secret []byte, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{pool: pool, secret: secret, accessTTL: accessTTL, refreshTTL: refreshTTL, now: func() time.Time { return time.Now().UTC() }}
}

type Account struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

type TokenPair struct {
	AccessToken  string     `json:"access_token"`
	RefreshToken string     `json:"refresh_token,omitempty"` // kosong = ada di cookie (web_session.go)
	TokenType    string     `json:"token_type"`
	ExpiresIn    int        `json:"expires_in"` // detik
	Account      Account    `json:"account"`
	CompanyID    *uuid.UUID `json:"company_id"`
}

type RefreshResult struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// Claims adalah isi token akses. cid = perusahaan aktif; kosong bila akun belum punya perusahaan.
type Claims struct {
	CID string `json:"cid,omitempty"`
	SID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// Login memeriksa email + kata sandi lalu membuat sesi baru (akun tanpa MFA).
func (s *Service) Login(ctx context.Context, email, password string) (TokenPair, error) {
	return s.LoginMFA(ctx, email, password, "")
}

// LoginMFA seperti Login; akun dengan MFA TOTP aktif wajib menyertakan kode (ErrMFARequired bila kosong).
func (s *Service) LoginMFA(ctx context.Context, email, password, totp string) (TokenPair, error) {
	return s.LoginChannel(ctx, email, password, totp, "")
}

// LoginChannel seperti LoginMFA; login = email atau username. channel web/mobile mewajibkan izin web:view /
// mobile:view di perusahaan bawaan (ErrChannel); "" = tanpa cek kanal. Aturan akses aplikasi: lihat checkEntry.
// Sandi salah → *BadLoginError; yang ke-6 dalam 15 menit mengunci akun 15 menit → *LoginLimitError.
func (s *Service) LoginChannel(ctx context.Context, email, password, totp, channel string) (TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var acc Account
	var hash *string
	var status string
	var mfa bool
	err := s.pool.QueryRow(ctx, accountByLoginSQL, email).
		Scan(&acc.ID, &acc.Name, &acc.Email, &hash, &status, &mfa)
	unknown := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !unknown {
		return TokenPair{}, err
	}
	// Dihitung per akun (email dan username berbagi hitungan) sebelum sandi diperiksa, agar permintaan serentak tidak lolos.
	limitKey := "hr:login-fail:acc:" + acc.ID.String()
	if unknown {
		limitKey = "hr:login-fail:acc:" + crypto.HashToken(email)
	}
	left, err := s.hitLogin(ctx, limitKey, loginMaxAccount)
	if err != nil {
		return TokenPair{}, err
	}
	if hash == nil || status != "active" || !crypto.VerifyPassword(*hash, password) {
		if left == 0 {
			s.rdb.Expire(ctx, limitKey, loginWindow) // kunci penuh 15 menit sejak salah terakhir
		}
		return TokenPair{}, &BadLoginError{Left: left}
	}
	s.clearLogin(ctx, limitKey)
	if mfa {
		if strings.TrimSpace(totp) == "" {
			return TokenPair{}, ErrMFARequired
		}
		if err := s.checkTOTP(ctx, acc.ID, totp, true); err != nil {
			return TokenPair{}, err
		}
	}

	cid, err := s.defaultCompany(ctx, acc.ID)
	if err != nil {
		return TokenPair{}, err
	}
	if cid != nil {
		role, perms, apps, err := s.loadRolePerms(ctx, *cid, acc.ID, uuid.Nil)
		if err != nil {
			return TokenPair{}, err
		}
		if err := checkEntry(role, perms, apps, channel); err != nil {
			return TokenPair{}, err
		}
	}
	sessionID, refresh, err := s.newSession(ctx, acc.ID, cid, "password")
	if err != nil {
		return TokenPair{}, err
	}
	access, err := s.issueAccess(acc.ID, cid, sessionID)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.accessTTL.Seconds()),
		Account:      acc,
		CompanyID:    cid,
	}, nil
}

// Member adalah akun anggota perusahaan yang lolos verifikasi kata sandi (login aplikasi eksternal).
type Member struct {
	Account     Account  `json:"account"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// VerifyMember memeriksa email + kata sandi akun lokal dan keanggotaan di perusahaan, tanpa membuat sesi.
// Akun bukan anggota → ErrNoAccess; anggota tanpa akses HR → ErrNoApp.
// totp wajib bila MFA akun aktif (ErrMFARequired / ErrMFAInvalid / ErrMFALocked).
func (s *Service) VerifyMember(ctx context.Context, companyID uuid.UUID, email, password, totp string) (Member, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var m Member
	var hash *string
	var status string
	var mfa bool
	err := s.pool.QueryRow(ctx, accountByLoginSQL, email).
		Scan(&m.Account.ID, &m.Account.Name, &m.Account.Email, &hash, &status, &mfa)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrBadCredentials
	}
	if err != nil {
		return Member{}, err
	}
	if hash == nil || status != "active" || !crypto.VerifyPassword(*hash, password) {
		return Member{}, ErrBadCredentials
	}
	if mfa {
		if strings.TrimSpace(totp) == "" {
			return Member{}, ErrMFARequired
		}
		if err := s.checkTOTP(ctx, m.Account.ID, totp, true); err != nil {
			return Member{}, err
		}
	}
	role, perms, apps, err := s.loadRolePerms(ctx, companyID, m.Account.ID, uuid.Nil)
	if err != nil {
		return Member{}, err
	}
	if !slices.Contains(apps, AppHR) {
		return m, ErrNoApp
	}
	m.Role, m.Permissions = role, Principal{Perms: perms}.PermStrings()
	return m, nil
}

// Refresh merotasi refresh token: token lama langsung tidak berlaku.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (RefreshResult, error) {
	if refreshToken == "" {
		return RefreshResult{}, ErrInvalidSession
	}
	var sessID, accountID uuid.UUID
	var companyID *uuid.UUID
	var expires time.Time
	var revoked *time.Time
	err := s.pool.QueryRow(ctx, `SELECT id, account_id, company_id, expires_at, revoked_at FROM auth_sessions WHERE refresh_hash = $1`,
		crypto.HashToken(refreshToken)).Scan(&sessID, &accountID, &companyID, &expires, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshResult{}, ErrInvalidSession
	}
	if err != nil {
		return RefreshResult{}, err
	}
	if revoked != nil || !expires.After(s.now()) {
		return RefreshResult{}, ErrInvalidSession
	}
	newRefresh, err := crypto.RandomToken(32)
	if err != nil {
		return RefreshResult{}, err
	}
	// Syarat hash lama: dari dua rotasi bersamaan hanya satu yang berhasil, dan logout di antaranya tidak tertimpa.
	tag, err := s.pool.Exec(ctx, `UPDATE auth_sessions SET refresh_hash = $1, expires_at = $2 WHERE id = $3 AND refresh_hash = $4 AND revoked_at IS NULL`,
		crypto.HashToken(newRefresh), s.now().Add(s.refreshTTL), sessID, crypto.HashToken(refreshToken))
	if err != nil {
		return RefreshResult{}, err
	}
	if tag.RowsAffected() == 0 {
		return RefreshResult{}, ErrInvalidSession
	}
	access, err := s.issueAccess(accountID, companyID, sessID)
	if err != nil {
		return RefreshResult{}, err
	}
	return RefreshResult{AccessToken: access, RefreshToken: newRefresh, TokenType: "Bearer", ExpiresIn: int(s.accessTTL.Seconds())}, nil
}

// Logout mencabut sesi milik refresh token. Idempoten.
// idle = keluar karena tidak ada aktivitas di HR: sesi yang sedang membuka IAS tidak dicabut (mencabutnya mengeluarkan
// orang yang masih bekerja di IAS), hanya refresh token-nya yang dimatikan. Pencabutan lain tetap menjangkau IAS.
func (s *Service) Logout(ctx context.Context, refreshToken string, idle bool) error {
	if refreshToken == "" {
		return nil
	}
	dead, err := crypto.RandomToken(32)
	if err != nil {
		return err
	}
	var accountID uuid.UUID
	err = s.pool.QueryRow(ctx, `UPDATE auth_sessions SET
			revoked_at = CASE WHEN $2 AND ias_company_id IS NOT NULL THEN NULL ELSE now() END,
			refresh_hash = CASE WHEN $2 AND ias_company_id IS NOT NULL THEN $3 ELSE refresh_hash END
		WHERE refresh_hash = $1 AND revoked_at IS NULL RETURNING account_id`,
		crypto.HashToken(refreshToken), idle, crypto.HashToken(dead)).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err == nil {
		s.PushIAS(uuid.Nil, accountID)
	}
	return err
}

// SwitchCompany mengganti perusahaan aktif pada sesi lalu menerbitkan access token baru; syarat masuknya sama dengan login.
func (s *Service) SwitchCompany(ctx context.Context, p Principal, companyID uuid.UUID, channel string) (string, error) {
	if p.SessionID == uuid.Nil {
		return "", ErrInvalidSession
	}
	role, perms, apps, err := s.loadRolePerms(ctx, companyID, p.AccountID, p.SessionID)
	if err != nil {
		return "", err
	}
	if err := checkEntry(role, perms, apps, channel); err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE auth_sessions SET company_id = $1 WHERE id = $2 AND account_id = $3`,
		companyID, p.SessionID, p.AccountID); err != nil {
		return "", err
	}
	return s.issueAccess(p.AccountID, &companyID, p.SessionID)
}

// AccountByID membaca profil akun untuk /me.
func (s *Service) AccountByID(ctx context.Context, accountID uuid.UUID) (Account, error) {
	var acc Account
	err := s.pool.QueryRow(ctx, `SELECT id, name, email FROM accounts WHERE id = $1`, accountID).Scan(&acc.ID, &acc.Name, &acc.Email)
	return acc, err
}

// defaultCompany memilih perusahaan pertama akun; yang punya akses HR didahulukan, lalu yang punya aplikasi lain.
func (s *Service) defaultCompany(ctx context.Context, accountID uuid.UUID) (*uuid.UUID, error) {
	var cid uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT company_id FROM company_members WHERE account_id = $1
		ORDER BY 'hr' = ANY(apps) DESC, apps <> '{}' DESC, created_at, company_id LIMIT 1`, accountID).Scan(&cid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cid, nil
}

func (s *Service) newSession(ctx context.Context, accountID uuid.UUID, companyID *uuid.UUID, method string) (uuid.UUID, string, error) {
	refresh, err := crypto.RandomToken(32)
	if err != nil {
		return uuid.Nil, "", err
	}
	sessionID := uuid.New()
	expires := s.now().Add(s.refreshTTL)
	_, err = s.pool.Exec(ctx, `INSERT INTO auth_sessions (id, account_id, company_id, refresh_hash, method, expires_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		sessionID, accountID, companyID, crypto.HashToken(refresh), method, expires)
	if err != nil {
		return uuid.Nil, "", err
	}
	return sessionID, refresh, nil
}

func (s *Service) issueAccess(accountID uuid.UUID, companyID *uuid.UUID, sessionID uuid.UUID) (string, error) {
	now := s.now()
	c := Claims{
		SID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   accountID.String(),
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
		},
	}
	if companyID != nil {
		c.CID = companyID.String()
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
}

// Principal adalah identitas pemanggil yang sudah diverifikasi, disimpan di context request.
type Principal struct {
	AccountID uuid.UUID
	CompanyID uuid.UUID // uuid.Nil = belum ada perusahaan aktif
	SessionID uuid.UUID
	Role      string
	Perms     map[rbac.Perm]bool
	Apps      []string // akses aplikasi di perusahaan aktif: hr, ias
}

// Can benar bila pemanggil punya izin modul:aksi.
func (p Principal) Can(module, action string) bool {
	return p.Perms[rbac.Perm{Module: module, Action: action}]
}

// PermStrings mengembalikan izin dalam bentuk terurut "modul:aksi".
func (p Principal) PermStrings() []string {
	out := make([]string, 0, len(p.Perms))
	for perm, ok := range p.Perms {
		if ok {
			out = append(out, perm.String())
		}
	}
	slices.Sort(out)
	return out
}

type ctxKey struct{}

type deviceKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// WithDeviceID menyimpan identitas perangkat (header X-Device-ID) di context untuk ikatan perangkat.
func WithDeviceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, deviceKey{}, id)
}

// DeviceIDFrom membaca identitas perangkat dari context; kosong bila tidak dikirim.
func DeviceIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(deviceKey{}).(string)
	return id
}

// normalizeDeviceID menerima pengenal perangkat 1–128 karakter (huruf, angka, - _ . :).
func normalizeDeviceID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 {
		return ""
	}
	for _, r := range raw {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == ':') {
			return ""
		}
	}
	return raw
}

// From mengambil Principal dari context; ok=false bila request belum diautentikasi.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// liveSessionSQL benar bila sesi $2 milik akun $1 belum dicabut.
const liveSessionSQL = `EXISTS (SELECT 1 FROM auth_sessions WHERE account_id = $1 AND id = $2 AND revoked_at IS NULL)`

// loadRolePerms membaca peran, izin, dan aplikasi akun di perusahaan. sessionID yang sudah dicabut → ErrInvalidSession; uuid.Nil = belum ada sesi.
func (s *Service) loadRolePerms(ctx context.Context, companyID, accountID, sessionID uuid.UUID) (string, map[rbac.Perm]bool, []string, error) {
	perms := map[rbac.Perm]bool{}
	var role string
	var apps []string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.name, cm.apps, rp.module, rp.action, `+liveSessionSQL+`
			FROM company_members cm
			JOIN roles r ON r.id = cm.role_id
			LEFT JOIN role_permissions rp ON rp.role_id = cm.role_id
			WHERE cm.account_id = $1 AND cm.company_id = $3`, accountID, sessionID, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		found, live := false, false
		for rows.Next() {
			var name string
			var mod, act *string
			if err := rows.Scan(&name, &apps, &mod, &act, &live); err != nil {
				return err
			}
			if !found {
				role, found = name, true
			}
			if mod != nil && act != nil {
				perms[rbac.Perm{Module: *mod, Action: *act}] = true
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !found {
			return ErrNoAccess
		}
		if !live && sessionID != uuid.Nil {
			return ErrInvalidSession
		}
		if role == "owner" {
			// owner = Administrator: selalu punya semua izin, termasuk modul katalog yang ditambah kemudian.
			for _, p := range rbac.All() {
				perms[p] = true
			}
		}
		return nil
	})
	return role, perms, apps, err
}

func channelAllowed(role string, perms map[rbac.Perm]bool, channel string) bool {
	return role == "owner" || perms[rbac.Perm{Module: channel, Action: "view"}]
}

// Authenticate memverifikasi Bearer access token dan memuat izin peran untuk perusahaan di token.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	unauthorized := func(w http.ResponseWriter) {
		httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-001", "Sesi tidak valid. Silakan masuk lagi.", nil)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d := normalizeDeviceID(r.Header.Get("X-Device-ID")); d != "" {
			r = r.WithContext(WithDeviceID(r.Context(), d))
		}
		h := r.Header.Get("Authorization")
		if len(h) < 7 || !strings.EqualFold(h[:7], "Bearer ") {
			unauthorized(w)
			return
		}
		raw := strings.TrimSpace(h[7:])
		claims := &Claims{}
		tok, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, errors.New("algoritma tidak didukung")
			}
			return s.secret, nil
		}, jwt.WithIssuer(tokenIssuer), jwt.WithExpirationRequired())
		if err != nil || !tok.Valid {
			unauthorized(w)
			return
		}
		accountID, err := uuid.Parse(claims.Subject)
		if err != nil {
			unauthorized(w)
			return
		}
		sessionID, err := uuid.Parse(claims.SID)
		if err != nil || sessionID == uuid.Nil {
			unauthorized(w)
			return
		}
		p := Principal{AccountID: accountID, SessionID: sessionID}
		if claims.CID != "" {
			cid, err := uuid.Parse(claims.CID)
			if err != nil {
				unauthorized(w)
				return
			}
			role, perms, apps, err := s.loadRolePerms(r.Context(), cid, accountID, sessionID)
			if errors.Is(err, ErrInvalidSession) {
				unauthorized(w)
				return
			}
			if errors.Is(err, ErrNoAccess) {
				httpx.Error(w, http.StatusForbidden, "HR-AUTH-003", "Anda bukan anggota perusahaan ini.", nil)
				return
			}
			if err != nil {
				httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
				return
			}
			p.CompanyID, p.Role, p.Perms, p.Apps = cid, role, perms, apps
			// Rute auth (me, logout, sesi) tetap boleh: dipakai portal akun khusus IAS dan agar pengguna bisa keluar.
			if !strings.HasPrefix(r.URL.Path, "/api/v1/auth/") && !iasChat(r, apps) {
				if !slices.Contains(apps, AppHR) {
					writeNoApp(w)
					return
				}
				if !channelAllowed(role, perms, ChannelOf(r)) {
					writeChannelErr(w, ChannelOf(r))
					return
				}
			}
		} else {
			var live bool
			if err := s.pool.QueryRow(r.Context(), `SELECT `+liveSessionSQL, accountID, sessionID).Scan(&live); err != nil {
				httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
				return
			}
			if !live {
				unauthorized(w)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// Require memastikan pemanggil punya perusahaan aktif dan izin modul:aksi.
func Require(module, action string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := From(r.Context())
			if !ok {
				httpx.Error(w, http.StatusUnauthorized, "HR-AUTH-001", "Sesi tidak valid. Silakan masuk lagi.", nil)
				return
			}
			if p.CompanyID == uuid.Nil {
				httpx.Error(w, http.StatusForbidden, "HR-AUTH-002", "Pilih perusahaan terlebih dahulu.", nil)
				return
			}
			if !p.Can(module, action) {
				httpx.Error(w, http.StatusForbidden, "HR-AUTH-004", "Anda tidak punya izin untuk aksi ini.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeChannelErr(w http.ResponseWriter, channel string) {
	app := "web"
	if channel == ChannelMobile {
		app = "mobile"
	}
	httpx.Error(w, http.StatusForbidden, "HR-AUTH-020", "Peran Anda tidak diizinkan memakai aplikasi "+app+". Hubungi admin HR.", nil)
}
