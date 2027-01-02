package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SSOConfig konfigurasi Eraya SSO (OpenID Connect authorization code + PKCE).
type SSOConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// Enabled benar bila ketiga nilai wajib terisi.
func (c SSOConfig) Enabled() bool {
	return c.Issuer != "" && c.ClientID != "" && c.RedirectURI != ""
}

const ssoCookie = "eraya_sso"
const ssoStateTTL = 10 * time.Minute

var (
	ErrSSONotConfigured = errors.New("eraya sso belum dikonfigurasi")
	ErrSSOState         = errors.New("state sso tidak valid atau kedaluwarsa")
	ErrSSOEmailRequired = errors.New("akun Eraya tidak memiliki email")
	ErrSSODisabled      = errors.New("akun dinonaktifkan")
)

type ssoDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

type ssoState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Redirect string `json:"r"`
	Exp      int64  `json:"e"`
}

type idClaims struct {
	Iss               string `json:"iss"`
	Sub               string `json:"sub"`
	Aud               any    `json:"aud"`
	Exp               int64  `json:"exp"`
	Nonce             string `json:"nonce"`
	Email             string `json:"email"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
}

// SSOService menangani alur Eraya SSO: discovery, tukar kode, verifikasi id_token.
type SSOService struct {
	cfg        SSOConfig
	webBaseURL string
	httpClient *http.Client
	mu         sync.Mutex
	disc       *ssoDiscovery
	discAt     time.Time
}

func NewSSO(cfg SSOConfig, webBaseURL string) *SSOService {
	return &SSOService{
		cfg:        cfg,
		webBaseURL: strings.TrimRight(webBaseURL, "/"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *SSOService) Enabled() bool { return s.cfg.Enabled() }

func (s *SSOService) discover(ctx context.Context) (*ssoDiscovery, error) {
	s.mu.Lock()
	if s.disc != nil && time.Since(s.discAt) < time.Hour {
		d := s.disc
		s.mu.Unlock()
		return d, nil
	}
	s.mu.Unlock()

	// Issuer boleh berupa URL penuh (mis. https://sso.eraya.id) atau URL dengan path.
	endpoint := strings.TrimRight(s.cfg.Issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sso discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sso discovery: status %d", resp.StatusCode)
	}
	var d ssoDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("sso discovery decode: %w", err)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" {
		return nil, errors.New("sso discovery: endpoint tidak lengkap")
	}
	s.mu.Lock()
	s.disc, s.discAt = &d, time.Now()
	s.mu.Unlock()
	return &d, nil
}

// pkceChallenge = BASE64URL(SHA256(verifier)) tanpa padding.
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// sanitizeRedirect hanya mengizinkan path lokal yang diawali satu "/" (bukan "//" atau URL penuh), tanpa "\" dan karakter kontrol.
func sanitizeRedirect(raw string) string {
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.ContainsFunc(raw, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
		return "/"
	}
	return raw
}

func (s *SSOService) signState(st ssoState) (string, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(s.cfg.ClientSecret))
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

func (s *SSOService) verifyState(value string) (ssoState, error) {
	var st ssoState
	payload, sig, ok := strings.Cut(value, ".")
	if !ok {
		return st, ErrSSOState
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.ClientSecret))
	mac.Write([]byte(payload))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return st, ErrSSOState
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return st, ErrSSOState
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, ErrSSOState
	}
	if time.Now().Unix() > st.Exp {
		return st, ErrSSOState
	}
	return st, nil
}

type ssoTokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
}

func (s *SSOService) exchange(ctx context.Context, d *ssoDiscovery, code, verifier string) (ssoTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.cfg.RedirectURI},
		"client_id":     {s.cfg.ClientID},
		"code_verifier": {verifier},
	}
	if s.cfg.ClientSecret != "" {
		form.Set("client_secret", s.cfg.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return ssoTokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return ssoTokenResponse{}, fmt.Errorf("sso token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ssoTokenResponse{}, fmt.Errorf("sso token: status %d", resp.StatusCode)
	}
	var tr ssoTokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tr); err != nil {
		return ssoTokenResponse{}, fmt.Errorf("sso token decode: %w", err)
	}
	if tr.IDToken == "" || tr.AccessToken == "" {
		return ssoTokenResponse{}, errors.New("sso token: respons tidak lengkap")
	}
	return tr, nil
}

// parseIDToken membaca klaim id_token (sudah diterima langsung dari token endpoint lewat TLS)
// lalu memvalidasi issuer, audiens, masa berlaku, dan nonce.
func (s *SSOService) parseIDToken(raw string, issuer, nonce string) (idClaims, error) {
	var c idClaims
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return c, errors.New("id_token tidak valid")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, errors.New("id_token tidak dapat dibaca")
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, errors.New("id_token tidak dapat dibaca")
	}
	if c.Iss != issuer {
		return c, errors.New("id_token issuer tidak cocok")
	}
	if !audContains(c.Aud, s.cfg.ClientID) {
		return c, errors.New("id_token audiens tidak cocok")
	}
	if c.Exp == 0 || time.Now().Unix() > c.Exp {
		return c, errors.New("id_token kedaluwarsa")
	}
	if c.Nonce != nonce {
		return c, errors.New("id_token nonce tidak cocok")
	}
	if c.Sub == "" {
		return c, errors.New("id_token tanpa sub")
	}
	if c.Email == "" && strings.Contains(c.PreferredUsername, "@") {
		c.Email = c.PreferredUsername
	}
	if c.Name == "" {
		c.Name = c.PreferredUsername
	}
	return c, nil
}

func audContains(aud any, clientID string) bool {
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

// LoginSSO mencari/menautkan akun lewat (issuer, sub), lalu membuat sesi baru.
func (s *Service) LoginSSO(ctx context.Context, issuer, sub, email, name string) (TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	var accountID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT account_id FROM account_identities WHERE issuer = $1 AND sub = $2`, issuer, sub).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		if email == "" {
			return TokenPair{}, ErrSSOEmailRequired
		}
		// Penautan ke akun lokal hanya bila emailnya terverifikasi (HR-ORG-02); akun khusus SSO selalu boleh.
		var linkable bool
		err = s.pool.QueryRow(ctx, `SELECT id, (email_verified_at IS NOT NULL OR password_hash IS NULL) FROM accounts WHERE lower(email) = $1`, email).Scan(&accountID, &linkable)
		if err == nil && !linkable {
			return TokenPair{}, ErrEmailUnverified
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if name == "" {
				name = email
			}
			err = s.pool.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash, email_verified_at) VALUES ($1, $2, NULL, now()) RETURNING id`, email, name).Scan(&accountID)
			if err != nil {
				// Balapan dua login bersamaan: coba baca akun yang baru dibuat.
				if sel := s.pool.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email) = $1`, email).Scan(&accountID); sel != nil {
					return TokenPair{}, err
				}
			}
		} else if err != nil {
			return TokenPair{}, err
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO account_identities (issuer, sub, account_id) VALUES ($1, $2, $3) ON CONFLICT (issuer, sub) DO NOTHING`,
			issuer, sub, accountID); err != nil {
			return TokenPair{}, err
		}
	} else if err != nil {
		return TokenPair{}, err
	}

	var acc Account
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT id, name, email, status FROM accounts WHERE id = $1`, accountID).Scan(&acc.ID, &acc.Name, &acc.Email, &status); err != nil {
		return TokenPair{}, err
	}
	if status != "active" {
		return TokenPair{}, ErrSSODisabled
	}
	cid, err := s.defaultCompany(ctx, acc.ID)
	if err != nil {
		return TokenPair{}, err
	}
	if cid != nil {
		// Kanal tidak diketahui di callback SSO (dipakai web dan mobile); Authenticate yang memeriksanya.
		role, perms, apps, err := s.loadRolePerms(ctx, *cid, acc.ID, uuid.Nil)
		if err != nil {
			return TokenPair{}, err
		}
		if err := checkEntry(role, perms, apps, ""); err != nil {
			return TokenPair{}, err
		}
	}
	sessionID, refresh, err := s.newSession(ctx, acc.ID, cid, "eraya")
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

// Session adalah satu sesi/perangkat yang masih aktif untuk akun.
type Session struct {
	ID        uuid.UUID `json:"id"`
	Method    string    `json:"method"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

// ListSessions mengembalikan sesi aktif (belum dicabut, belum kedaluwarsa) milik akun.
func (s *Service) ListSessions(ctx context.Context, accountID, currentSessionID uuid.UUID) ([]Session, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, method, created_at, expires_at FROM auth_sessions
		WHERE account_id = $1 AND revoked_at IS NULL AND expires_at > now() ORDER BY created_at DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.ID, &sess.Method, &sess.CreatedAt, &sess.ExpiresAt); err != nil {
			return nil, err
		}
		sess.Current = sess.ID == currentSessionID
		out = append(out, sess)
	}
	return out, rows.Err()
}

// RevokeSession mencabut satu sesi milik akun (mis. perangkat hilang).
func (s *Service) RevokeSession(ctx context.Context, accountID, sessionID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL`, sessionID, accountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidSession
	}
	s.PushIAS(uuid.Nil, accountID)
	return nil
}
