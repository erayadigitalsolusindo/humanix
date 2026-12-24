package directory

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/validate"
	"eraya-hr/backend/internal/rbac"
)

type Service struct {
	pool       *pgxpool.Pool
	send       SendFunc // nil = SMTP nonaktif, undangan ditolak
	webBaseURL string

	iasCompanies bool
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Bootstrap membuat akun pemilik pertama + organisasi + perusahaan + peran sistem + keanggotaan.
// Satu transaksi: gagal di tengah = tidak ada yang tersimpan.
func (s *Service) Bootstrap(ctx context.Context, in BootstrapInput) (Company, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	in.Organization = strings.TrimSpace(in.Organization)
	in.Company = strings.TrimSpace(in.Company)
	if in.Organization == "" {
		in.Organization = in.Company
	}
	e := validate.Errors{}
	validate.Required(e, "email", in.Email)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	validate.Required(e, "name", in.Name)
	validate.Required(e, "company", in.Company)
	validate.MaxLen(e, "name", in.Name, 200)
	validate.MaxLen(e, "company", in.Company, 200)
	validate.MaxLen(e, "organization", in.Organization, 200)
	if len(in.Password) < 8 {
		e.Add("password", "minimal 8 karakter")
	}
	if !e.OK() {
		return Company{}, &InputError{Fields: e}
	}

	hash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return Company{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Company{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op setelah commit

	var accountID, orgID uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1, $2, $3) RETURNING id`,
		in.Email, in.Name, hash).Scan(&accountID)
	if err != nil {
		if isUnique(err) {
			return Company{}, ErrEmailTaken
		}
		return Company{}, err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, in.Organization).Scan(&orgID); err != nil {
		return Company{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, account_id, role) VALUES ($1, $2, 'owner')`, orgID, accountID); err != nil {
		return Company{}, err
	}
	co, err := insertCompany(ctx, tx, orgID, CompanyInput{Name: in.Company})
	if err != nil {
		return Company{}, err
	}
	// Kredensial IAS dari environment dipakai perusahaan pertama instalasi ini saja (migrasi 0067).
	if _, err := tx.Exec(ctx, `UPDATE companies SET ias_env = true WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM companies WHERE ias_env)`, co.ID); err != nil {
		return Company{}, err
	}
	// RLS: pasang perusahaan aktif untuk transaksi ini sebelum menulis tabel bertenant.
	if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, co.ID.String()); err != nil {
		return Company{}, err
	}
	ownerRoleID, err := insertDefaultRoles(ctx, tx, co.ID)
	if err != nil {
		return Company{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1, $2, $3)`, co.ID, accountID, ownerRoleID); err != nil {
		return Company{}, err
	}
	if err := activity.Log(ctx, tx, co.ID, &accountID, "company.create", "company", co.ID.String(), map[string]any{"name": co.Name, "bootstrap": true}); err != nil {
		return Company{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Company{}, err
	}
	return co, nil
}

// CreateCompany menambah perusahaan baru di organisasi milik akun; akun menjadi pemiliknya.
func (s *Service) CreateCompany(ctx context.Context, accountID uuid.UUID, in CompanyInput) (Company, error) {
	if err := s.checkCompany(&in); err != nil {
		return Company{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Company{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op setelah commit

	var orgID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT organization_id FROM memberships WHERE account_id = $1 AND role = 'owner' ORDER BY created_at LIMIT 1`, accountID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, ErrNotOrgOwner
	}
	if err != nil {
		return Company{}, err
	}
	co, err := insertCompany(ctx, tx, orgID, in)
	if err != nil {
		return Company{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, co.ID.String()); err != nil {
		return Company{}, err
	}
	ownerRoleID, err := insertDefaultRoles(ctx, tx, co.ID)
	if err != nil {
		return Company{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1, $2, $3)`, co.ID, accountID, ownerRoleID); err != nil {
		return Company{}, err
	}
	if err := activity.Log(ctx, tx, co.ID, &accountID, "company.create", "company", co.ID.String(), map[string]any{"name": co.Name, "ias": in.IAS != nil}); err != nil {
		return Company{}, err
	}
	if in.IAS != nil {
		if err := requestIAS(ctx, tx, co.ID, accountID, *in.IAS); err != nil {
			return Company{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Company{}, err
	}
	return co, nil
}

// ListCompanies mengembalikan perusahaan tempat akun menjadi anggota.
func (s *Service) ListCompanies(ctx context.Context, accountID uuid.UUID) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.organization_id, c.name, COALESCE(c.legal_name, ''), COALESCE(c.npwp, ''), c.timezone, c.created_at,
			c.code, c.ias_id IS NOT NULL, c.ias_sync_pending, COALESCE(c.ias_sync_error, ''),
			EXISTS (SELECT 1 FROM memberships m WHERE m.organization_id = c.organization_id AND m.account_id = $1 AND m.role = 'owner')
		FROM company_members cm
		JOIN companies c ON c.id = cm.company_id
		WHERE cm.account_id = $1
		ORDER BY c.created_at, c.name`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Company{}
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.OrganizationID, &c.Name, &c.LegalName, &c.NPWP, &c.Timezone, &c.CreatedAt,
			&c.Code, &c.IASLinked, &c.IASSyncPending, &c.IASSyncError, &c.CanEdit); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListRoles mengembalikan peran dan izinnya untuk perusahaan aktif.
func (s *Service) ListRoles(ctx context.Context, companyID uuid.UUID) ([]Role, error) {
	out := []Role{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, COALESCE(label, name), is_system FROM roles WHERE company_id = $1 ORDER BY created_at, name`, companyID)
		if err != nil {
			return err
		}
		idx := map[uuid.UUID]int{}
		for rows.Next() {
			var r Role
			if err := rows.Scan(&r.ID, &r.Name, &r.Label, &r.IsSystem); err != nil {
				rows.Close()
				return err
			}
			idx[r.ID] = len(out)
			out = append(out, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		prows, err := tx.Query(ctx, `SELECT role_id, module, action FROM role_permissions WHERE company_id = $1`, companyID)
		if err != nil {
			return err
		}
		defer prows.Close()
		for prows.Next() {
			var rid uuid.UUID
			var p rbac.Perm
			if err := prows.Scan(&rid, &p.Module, &p.Action); err != nil {
				return err
			}
			if i, ok := idx[rid]; ok {
				out[i].Permissions = append(out[i].Permissions, p.String())
			}
		}
		if err := prows.Err(); err != nil {
			return err
		}
		for i := range out {
			sort.Strings(out[i].Permissions)
		}
		return nil
	})
	return out, err
}

// ListMembers mengembalikan anggota perusahaan aktif beserta perannya.
func (s *Service) ListMembers(ctx context.Context, companyID uuid.UUID) ([]Member, error) {
	out := []Member{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT cm.account_id, a.name, a.email, COALESCE(a.username,''), cm.role_id, r.name, a.email_verified_at IS NOT NULL, cm.created_at,
				cm.apps, COALESCE(cm.ias_role, ''), cm.ias_sync_pending, COALESCE(cm.ias_sync_error, '')
			FROM company_members cm
			JOIN accounts a ON a.id = cm.account_id
			JOIN roles r ON r.id = cm.role_id
			WHERE cm.company_id = $1
			ORDER BY a.name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m Member
			if err := rows.Scan(&m.AccountID, &m.Name, &m.Email, &m.Username, &m.RoleID, &m.Role, &m.EmailVerified, &m.JoinedAt,
				&m.Apps, &m.IASRole, &m.IASSyncPending, &m.IASSyncError); err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	return out, err
}

func insertCompany(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, in CompanyInput) (Company, error) {
	co := Company{OrganizationID: orgID, Name: in.Name, LegalName: in.LegalName, NPWP: in.NPWP, Code: in.Code, CanEdit: true}
	err := tx.QueryRow(ctx, `INSERT INTO companies (organization_id, name, legal_name, npwp, code)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5)
		RETURNING id, timezone, created_at`, orgID, in.Name, in.LegalName, in.NPWP, in.Code).
		Scan(&co.ID, &co.Timezone, &co.CreatedAt)
	return co, err
}

// insertDefaultRoles menyalin peran sistem ke perusahaan baru; mengembalikan id peran owner.
func insertDefaultRoles(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (uuid.UUID, error) {
	ownerID := uuid.Nil
	for _, r := range rbac.DefaultRoles {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO roles (company_id, name, label, is_system) VALUES ($1, $2, $3, true) RETURNING id`, companyID, r.Name, r.Label).Scan(&id); err != nil {
			return uuid.Nil, err
		}
		if r.Name == "owner" {
			ownerID = id
		}
		for _, p := range r.Perms {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1, $2, $3, $4)`,
				id, companyID, p.Module, p.Action); err != nil {
				return uuid.Nil, err
			}
		}
	}
	if ownerID == uuid.Nil {
		return uuid.Nil, errors.New("peran owner tidak ada di DefaultRoles")
	}
	return ownerID, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
