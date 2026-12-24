package ias

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/auth"
)

// ---- endpoint anggota IAS (scope members:write) ----

// Role adalah peran IAS yang bisa diberikan lewat API (tanpa owner).
type Role struct {
	Key string `json:"key"`
}

// MemberInput: akses yang diinginkan untuk satu akun HR di perusahaan IAS pemilik kunci.
type MemberInput struct {
	Issuer string `json:"issuer"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

func memberURI(sub uuid.UUID) string { return "/api/v1/members/" + sub.String() }

// GetRoles: GET /api/v1/roles.
func (c *Client) GetRoles(ctx context.Context) ([]Role, error) {
	raw, err := c.do(ctx, http.MethodGet, "/api/v1/roles", nil)
	if err != nil {
		return nil, err
	}
	var out []Role
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return out, nil
}

// Perm satu izin IAS, mis. {sales.invoices, create}.
type Perm struct {
	Module string `json:"module"`
	Action string `json:"action"`
}

// RolePermissions: izin tiap peran IAS (tanpa owner) dan pohon izin yang tersedia; acts = huruf aksi (v c e d a).
type RolePermissions struct {
	Roles []struct {
		Key         string `json:"key"`
		Permissions []Perm `json:"permissions"`
	} `json:"roles"`
	Tree []struct {
		Module string `json:"module"`
		Leaves []struct {
			Key  string `json:"key"`
			Acts string `json:"acts"`
		} `json:"leaves"`
	} `json:"tree"`
}

// GetRolePermissions: GET /api/v1/role-permissions (scope roles:write).
func (c *Client) GetRolePermissions(ctx context.Context) (out RolePermissions, err error) {
	raw, err := c.do(ctx, http.MethodGet, "/api/v1/role-permissions", nil)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return out, nil
}

// PutRolePermissions mengganti seluruh izin satu peran: PUT /api/v1/role-permissions/{key} (scope roles:write).
func (c *Client) PutRolePermissions(ctx context.Context, role string, perms []Perm) error {
	body, err := json.Marshal(map[string][]Perm{"permissions": perms})
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPut, "/api/v1/role-permissions/"+url.PathEscape(role), body)
	return err
}

// PutMember memberi akses atau mengubah peran: PUT /api/v1/members/{sub}. Aman diulang.
func (c *Client) PutMember(ctx context.Context, sub uuid.UUID, in MemberInput) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPut, memberURI(sub), body)
	return err
}

// DeleteMember mencabut akses: DELETE /api/v1/members/{sub}. Aman diulang.
func (c *Client) DeleteMember(ctx context.Context, sub uuid.UUID, issuer string) error {
	_, err := c.do(ctx, http.MethodDelete, memberURI(sub)+"?"+url.Values{"issuer": {issuer}}.Encode(), nil)
	return err
}

// LogoutMember mengakhiri sesi SSO IAS dari satu sesi HR, atau semuanya bila sid kosong. Aman diulang.
func (c *Client) LogoutMember(ctx context.Context, sub uuid.UUID, issuer, sid string) error {
	body, err := json.Marshal(map[string]string{"issuer": issuer, "sid": sid})
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPost, memberURI(sub)+"/logout", body)
	return err
}

// ---- pengiriman perubahan ----

// callTimeout: IAS yang macet tidak boleh menahan admin atau worker.
const callTimeout = 5 * time.Second

var errUnverified = errors.New("email akun belum diverifikasi di HR")

// Syncer mengirim keadaan yang sudah tersimpan di HR (akses, peran, logout) ke IAS. Kegagalan dibiarkan tertunda
// dan dicoba lagi oleh cmd/worker.
type Syncer struct {
	pool   *pgxpool.Pool
	store  *Store
	issuer string
	hr     *Client // nil = perusahaan tidak bisa dibuat dari HR
}

func NewSyncer(pool *pgxpool.Pool, store *Store, webBaseURL string) *Syncer {
	return &Syncer{pool: pool, store: store, issuer: auth.OIDCIssuer(webBaseURL)}
}

// Run mengirim semua yang tertunda, dibatasi satu perusahaan dan/atau satu akun (uuid.Nil = semua).
func (s *Syncer) Run(ctx context.Context, companyID, accountID uuid.UUID) {
	s.runCompanies(ctx, companyID)
	down := map[uuid.UUID]bool{} // perusahaan yang IAS-nya tidak menjawab: sisanya menunggu putaran berikutnya
	type member struct{ Company, Account uuid.UUID }
	rows, err := s.pool.Query(ctx, `SELECT company_id, account_id FROM company_members
		WHERE ias_sync_pending AND ($1::uuid = $3::uuid OR company_id = $1) AND ($2::uuid = $3::uuid OR account_id = $2) ORDER BY created_at`, companyID, accountID, uuid.Nil)
	if err != nil {
		slog.Error("ias sync", "err", err)
		return
	}
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[member])
	if err != nil {
		slog.Error("ias sync", "err", err)
		return
	}
	for _, m := range members {
		if down[m.Company] {
			continue
		}
		if err := s.pushMember(ctx, m.Company, m.Account); err != nil {
			slog.Warn("ias sync member", "company_id", m.Company, "account_id", m.Account, "err", err)
			down[m.Company] = unavailable(err)
		}
	}

	// Setelah 30 hari sesi IAS mana pun sudah kedaluwarsa sendiri.
	type session struct {
		ID, Account, Company uuid.UUID
		Revoked              bool
		LogoutAt             *time.Time
	}
	rows, err = s.pool.Query(ctx, `SELECT id, account_id, ias_company_id, revoked_at IS NOT NULL, ias_logout_at FROM auth_sessions
		WHERE ias_company_id IS NOT NULL AND (revoked_at > now() - interval '31 days' OR (revoked_at IS NULL AND ias_logout_at IS NOT NULL))
			AND ($1::uuid = $3::uuid OR ias_company_id = $1) AND ($2::uuid = $3::uuid OR account_id = $2) ORDER BY created_at`, companyID, accountID, uuid.Nil)
	if err != nil {
		slog.Error("ias logout", "err", err)
		return
	}
	sessions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[session])
	if err != nil {
		slog.Error("ias logout", "err", err)
		return
	}
	for _, x := range sessions {
		if down[x.Company] {
			continue
		}
		sid := ""
		if x.Revoked {
			sid = x.ID.String()
		}
		c, err := s.store.ClientFor(ctx, x.Company)
		if err == nil {
			err = call(ctx, func(ctx context.Context) error { return c.LogoutMember(ctx, x.Account, s.issuer, sid) })
		}
		if err != nil {
			slog.Warn("ias logout", "company_id", x.Company, "account_id", x.Account, "err", err)
			down[x.Company] = unavailable(err)
			continue
		}
		if x.Revoked { // sesi yang sudah dicabut tidak bisa membuka IAS lagi, jadi tandanya aman dihapus
			_, err = s.pool.Exec(ctx, `UPDATE auth_sessions SET ias_company_id = NULL, ias_logout_at = NULL WHERE id = $1`, x.ID)
		} else { // permintaan logout yang lebih baru tetap tertunda
			_, err = s.pool.Exec(ctx, `UPDATE auth_sessions SET ias_logout_at = NULL WHERE id = $1 AND ias_logout_at = $2`, x.ID, x.LogoutAt)
		}
		if err != nil {
			slog.Error("ias logout", "err", err)
		}
	}
}

func call(ctx context.Context, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return fn(ctx)
}

// pushMember mengirim keadaan terbaru satu anggota. Pengiriman untuk anggota yang sama (API dan worker) bergantian lewat
// kunci sesi PostgreSQL, bukan transaksi, agar kiriman lama tidak tiba setelah yang baru. Tanda tertunda hanya dihapus
// bila keadaannya masih sama dengan yang terkirim.
func (s *Syncer) pushMember(ctx context.Context, companyID, accountID uuid.UUID) error {
	// Dibaca sebelum memegang koneksi: dua koneksi per pengiriman bisa menghabiskan pool.
	c, err := s.store.ClientFor(ctx, companyID)
	if err != nil {
		return err
	}
	return s.locked(ctx, "ias-member "+companyID.String()+" "+accountID.String(), func(conn *pgxpool.Conn) error {
		return s.sendMember(ctx, conn, c, companyID, accountID)
	})
}

// locked menjalankan fn sambil memegang kunci sesi PostgreSQL bernama key.
func (s *Syncer) locked(ctx context.Context, key string, fn func(*pgxpool.Conn) error) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	lockCtx, cancel := context.WithTimeout(ctx, 2*callTimeout)
	_, err = conn.Exec(lockCtx, `SELECT pg_advisory_lock(hashtextextended($1, 0))`, key)
	cancel()
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
		defer cancel()
		if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, key); err != nil {
			_ = conn.Conn().Close(ctx) // koneksi ditutup = kunci lepas
		}
	}()
	return fn(conn)
}

func (s *Syncer) sendMember(ctx context.Context, conn *pgxpool.Conn, c *Client, companyID, accountID uuid.UUID) error {
	var apps []string
	var role string
	var pending, verified bool
	in := MemberInput{Issuer: s.issuer}
	err := conn.QueryRow(ctx, `SELECT cm.apps, COALESCE(cm.ias_role, ''), cm.ias_sync_pending, a.email, a.name,
			a.email_verified_at IS NOT NULL OR lower(a.email) LIKE '%' || $3
		FROM company_members cm JOIN accounts a ON a.id = cm.account_id
		WHERE cm.company_id = $1 AND cm.account_id = $2`, companyID, accountID, auth.PlaceholderDomain).
		Scan(&apps, &role, &pending, &in.Email, &in.Name, &verified)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !pending {
		return nil
	}
	if err != nil {
		return err
	}
	grant := slices.Contains(apps, auth.AppIAS)
	in.Role = role
	sendErr := errUnverified // IAS mempercayai email dari HR, jadi yang belum terbukti tidak dikirim
	if !grant || verified {
		sendErr = call(ctx, func(ctx context.Context) error {
			if grant {
				return c.PutMember(ctx, accountID, in)
			}
			return c.DeleteMember(ctx, accountID, s.issuer)
		})
	}
	// Admin yang menutup halaman tidak membatalkan pencatatan hasil.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
	defer cancel()
	// Owner IAS sudah punya akses penuh dan perannya tidak bisa diatur dari HR: selesai, dengan keterangan. Pencabutan
	// tetap diulang, karena baru berlaku setelah perannya diturunkan di IAS.
	note := ""
	if grant && ownerProtected(sendErr) {
		note, sendErr = Reason(sendErr), nil
	}
	if sendErr != nil {
		_, err = conn.Exec(saveCtx, `UPDATE company_members SET ias_sync_error = $3 WHERE company_id = $1 AND account_id = $2 AND ias_sync_pending`,
			companyID, accountID, Reason(sendErr))
		return errors.Join(sendErr, err)
	}
	_, err = conn.Exec(saveCtx, `UPDATE company_members SET ias_sync_pending = false, ias_sync_error = NULLIF($5, '')
		WHERE company_id = $1 AND account_id = $2 AND ('ias' = ANY(apps)) = $3 AND COALESCE(ias_role, '') = $4`, companyID, accountID, grant, role, note)
	return err
}

func ownerProtected(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && strings.Contains(ae.Body, `"owner_protected"`)
}

// unavailable: IAS mati, macet, atau belum diatur, jadi panggilan berikutnya pasti ikut gagal.
func unavailable(err error) bool {
	if errors.Is(err, errUnverified) {
		return false
	}
	var ae *APIError
	return !errors.As(err, &ae) || ae.Status >= 500 || ae.Status == http.StatusTooManyRequests || ae.Status == http.StatusUnauthorized
}

// Reason menjelaskan kegagalan pengiriman ke admin HR.
func Reason(err error) string {
	var ae *APIError
	switch {
	case errors.Is(err, errUnverified):
		return "Email akun belum diverifikasi di HR."
	case errors.Is(err, ErrNotConfigured):
		return "IAS belum diatur. Isi kredensialnya di menu Integrasi IAS."
	case !errors.As(err, &ae):
		return "IAS tidak bisa dihubungi."
	}
	for code, msg := range map[string]string{
		"invalid_credentials": "Kunci API IAS salah atau sudah dicabut.",
		"insufficient_scope":  "Kunci API IAS belum punya scope yang dibutuhkan (members:write, master:read). Centang di IAS, menu Pengaturan > API.",
		"ip_not_allowed":      "Alamat IP server HR tidak ada di daftar IP kunci API IAS.",
		"issuer_mismatch":     "SSO_ISSUER di server IAS bukan alamat Eraya HR ini.",
		"owner_protected":     "Akun ini pemilik (owner) di IAS; perannya hanya bisa diatur di IAS.",
		"identity_taken":      "Email ini di IAS sudah tertaut ke akun HR lain.",
		"account_disabled":    "Akun ini dinonaktifkan di IAS.",
		"role_not_found":      "Peran yang dipilih tidak ada di IAS.",
		"PLAN_LIMIT":          "Batas pengguna atau perusahaan paket IAS sudah penuh.",
		"company_linked":      "Perusahaan IAS ini sudah tertaut ke perusahaan HR lain.",
		"PLAN_EXPIRED":        "Langganan IAS sudah berakhir.",
		"COMPANY_SUSPENDED":   "Perusahaan ini ditangguhkan di IAS.",
	} {
		if strings.Contains(ae.Body, `"`+code+`"`) {
			return msg
		}
	}
	if ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed {
		return "Versi IAS belum mendukung pengaturan anggota dari HR. Perbarui IAS."
	}
	return fmt.Sprintf("IAS menolak permintaan (kode %d).", ae.Status)
}
