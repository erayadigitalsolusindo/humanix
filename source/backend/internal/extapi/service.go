package extapi

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/validate"
)

// Scopes yang bisa diberikan ke kredensial.
var Scopes = []string{"auth.login", "employees.read", "attendance.read", "org.read", "leave.read"}

var ErrNotFound = errors.New("kredensial API tidak ditemukan")

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

// Client adalah kredensial API; secret tidak pernah ikut dikembalikan kecuali sekali saat dibuat/dirotasi.
type Client struct {
	ID         uuid.UUID  `json:"id"`
	CompanyID  uuid.UUID  `json:"-"`
	Name       string     `json:"name"`
	KeyID      string     `json:"key_id"`
	Scopes     []string   `json:"scopes"`
	AllowedIPs []string   `json:"allowed_ips"`
	RateLimit  int        `json:"rate_limit"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	secretEnc  []byte
}

type ClientInput struct {
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	AllowedIPs []string `json:"allowed_ips"`
	RateLimit  int      `json:"rate_limit"`
}

// Issued = kredensial + secret polos (hanya ditampilkan sekali).
type Issued struct {
	Client Client `json:"client"`
	Secret string `json:"secret"`
}

type Service struct {
	pool *pgxpool.Pool
	key  []byte // SECRET_KEY server untuk Seal/Open
}

func New(pool *pgxpool.Pool, key []byte) *Service { return &Service{pool: pool, key: key} }

func (in *ClientInput) normalize() error {
	e := validate.Errors{}
	in.Name = strings.TrimSpace(in.Name)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	if len(in.Scopes) == 0 {
		e.Add("scopes", "pilih minimal satu scope")
	}
	for _, s := range in.Scopes {
		if !slices.Contains(Scopes, s) {
			e.Add("scopes", "scope tidak dikenal: "+s)
		}
	}
	slices.Sort(in.Scopes)
	in.Scopes = slices.Compact(in.Scopes)
	ips := make([]string, 0, len(in.AllowedIPs))
	for _, raw := range in.AllowedIPs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		p, err := parseIPOrCIDR(raw)
		if err != nil {
			e.Add("allowed_ips", "IP/CIDR tidak valid: "+raw)
			continue
		}
		ips = append(ips, p.String())
	}
	in.AllowedIPs = ips
	if in.RateLimit == 0 {
		in.RateLimit = 120
	}
	if in.RateLimit < 1 || in.RateLimit > 10000 {
		e.Add("rate_limit", "harus 1–10000 per menit")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func parseIPOrCIDR(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		return p.Masked(), err
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()), nil
}

// ipAllowed: daftar kosong = semua IP boleh.
func (c Client) ipAllowed(ip string) bool {
	if len(c.AllowedIPs) == 0 {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, raw := range c.AllowedIPs {
		if p, err := netip.ParsePrefix(raw); err == nil && p.Contains(a) {
			return true
		}
	}
	return false
}

func (c Client) has(scope string) bool { return slices.Contains(c.Scopes, scope) }

const clientCols = `id, company_id, name, key_id, scopes, allowed_ips, rate_limit, created_at, last_used_at, revoked_at, secret_enc`

func scanClient(row pgx.Row) (Client, error) {
	var c Client
	err := row.Scan(&c.ID, &c.CompanyID, &c.Name, &c.KeyID, &c.Scopes, &c.AllowedIPs, &c.RateLimit, &c.CreatedAt, &c.LastUsedAt, &c.RevokedAt, &c.secretEnc)
	return c, err
}

func (s *Service) List(ctx context.Context, companyID uuid.UUID) ([]Client, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+clientCols+` FROM api_clients WHERE company_id=$1 ORDER BY revoked_at IS NOT NULL, created_at DESC`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Client{}
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func newSecret() (keyID, secret string, err error) {
	k, err := crypto.RandomToken(12)
	if err != nil {
		return "", "", err
	}
	sec, err := crypto.RandomToken(32)
	if err != nil {
		return "", "", err
	}
	return "hk_" + k, "hs_" + sec, nil
}

func (s *Service) Create(ctx context.Context, companyID, actor uuid.UUID, in ClientInput) (Issued, error) {
	if err := in.normalize(); err != nil {
		return Issued{}, err
	}
	keyID, secret, err := newSecret()
	if err != nil {
		return Issued{}, err
	}
	enc, err := crypto.Seal(s.key, []byte(secret))
	if err != nil {
		return Issued{}, err
	}
	var c Client
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		c, err = scanClient(tx.QueryRow(ctx, `INSERT INTO api_clients (company_id, name, key_id, secret_enc, scopes, allowed_ips, rate_limit, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+clientCols, companyID, in.Name, keyID, enc, in.Scopes, in.AllowedIPs, in.RateLimit, actor))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actor, "api_client.create", "api_client", c.ID.String(), map[string]any{"name": c.Name, "key_id": keyID, "scopes": c.Scopes})
	})
	return Issued{Client: c, Secret: secret}, err
}

func (s *Service) Update(ctx context.Context, companyID, actor, id uuid.UUID, in ClientInput) (Client, error) {
	if err := in.normalize(); err != nil {
		return Client{}, err
	}
	var c Client
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		c, err = scanClient(tx.QueryRow(ctx, `UPDATE api_clients SET name=$3, scopes=$4, allowed_ips=$5, rate_limit=$6
			WHERE company_id=$1 AND id=$2 AND revoked_at IS NULL RETURNING `+clientCols, companyID, id, in.Name, in.Scopes, in.AllowedIPs, in.RateLimit))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actor, "api_client.update", "api_client", id.String(), in)
	})
	return c, err
}

// Rotate mengganti secret seketika; secret lama langsung tidak berlaku.
func (s *Service) Rotate(ctx context.Context, companyID, actor, id uuid.UUID) (Issued, error) {
	_, secret, err := newSecret()
	if err != nil {
		return Issued{}, err
	}
	enc, err := crypto.Seal(s.key, []byte(secret))
	if err != nil {
		return Issued{}, err
	}
	var c Client
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		c, err = scanClient(tx.QueryRow(ctx, `UPDATE api_clients SET secret_enc=$3 WHERE company_id=$1 AND id=$2 AND revoked_at IS NULL RETURNING `+clientCols, companyID, id, enc))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actor, "api_client.rotate", "api_client", id.String(), nil)
	})
	return Issued{Client: c, Secret: secret}, err
}

// Revoke mencabut kredensial permanen.
func (s *Service) Revoke(ctx context.Context, companyID, actor, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE api_clients SET revoked_at=now() WHERE company_id=$1 AND id=$2 AND revoked_at IS NULL`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &actor, "api_client.revoke", "api_client", id.String(), nil)
	})
}

// byKey mencari kredensial (termasuk yang dicabut) beserta secret polosnya untuk verifikasi.
func (s *Service) byKey(ctx context.Context, keyID string) (Client, string, error) {
	c, err := scanClient(s.pool.QueryRow(ctx, `SELECT `+clientCols+` FROM api_clients WHERE key_id=$1`, keyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, "", ErrNotFound
	}
	if err != nil {
		return Client{}, "", err
	}
	sec, err := crypto.Open(s.key, c.secretEnc)
	return c, string(sec), err
}

func (s *Service) touch(ctx context.Context, id uuid.UUID) {
	_, _ = s.pool.Exec(ctx, `UPDATE api_clients SET last_used_at=now() WHERE id=$1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, id)
}

func (s *Service) companyName(ctx context.Context, companyID uuid.UUID) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT name FROM companies WHERE id=$1`, companyID).Scan(&name)
	return name, err
}

// logLogin mencatat percobaan login eksternal ke activity_log (berhasil maupun gagal).
func (s *Service) logLogin(ctx context.Context, c Client, account *uuid.UUID, identifier, ip string, ok bool) error {
	return db.WithCompany(ctx, s.pool, c.CompanyID, func(tx pgx.Tx) error {
		return activity.Log(ctx, tx, c.CompanyID, account, "ext.auth.login", "api_client", c.ID.String(),
			map[string]any{"client": c.Name, "identifier": identifier, "ip": ip, "ok": ok})
	})
}
