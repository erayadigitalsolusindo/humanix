package directory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/rbac"
)

var (
	ErrRoleTaken    = errors.New("nama peran sudah dipakai")
	ErrRoleInUse    = errors.New("peran masih dipakai")
	ErrRoleNotFound = errors.New("peran tidak ditemukan")
	ErrRoleLocked   = errors.New("peran tidak bisa diubah")
	ErrEscalation   = errors.New("tidak boleh memberi izin yang tidak dimiliki")
)

// RoleDefInput membuat/mengubah peran dinamis. Name hanya dipakai saat membuat (dirujuk alur approval); Label = nama
// tampilan, hanya dipakai saat mengubah, kosong = tidak diubah.
type RoleDefInput struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Permissions []string `json:"permissions"`
}

// parsePerms memvalidasi "modul:aksi" terhadap katalog dan membuang duplikat.
func parsePerms(list []string) ([]rbac.Perm, error) {
	out := []rbac.Perm{}
	for _, raw := range list {
		mod, act, _ := strings.Cut(strings.TrimSpace(raw), ":")
		p := rbac.Perm{Module: mod, Action: act}
		if !rbac.Valid(p) {
			return nil, &InputError{Fields: map[string]string{"permissions": "izin tidak dikenal: " + raw}}
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// checkGrant: izin yang baru diberikan harus dimiliki pemberi (owner boleh semua).
func checkGrant(actor auth.Principal, added []rbac.Perm) error {
	if actor.Role == "owner" {
		return nil
	}
	for _, p := range added {
		if !actor.Perms[p] {
			return ErrEscalation
		}
	}
	return nil
}

func replacePerms(ctx context.Context, tx pgx.Tx, companyID, roleID uuid.UUID, perms []rbac.Perm) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE company_id=$1 AND role_id=$2`, companyID, roleID); err != nil {
		return err
	}
	for _, p := range perms {
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,$3,$4)`,
			roleID, companyID, p.Module, p.Action); err != nil {
			return err
		}
	}
	return nil
}

// checkLabel menolak nama tampilan yang sama dengan peran lain (mis. dua "Pemilik" di pilihan peran).
func checkLabel(ctx context.Context, tx pgx.Tx, companyID, roleID uuid.UUID, label string) error {
	var taken bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE company_id=$1 AND id<>$2 AND lower($3) IN (lower(name), lower(COALESCE(label, name))))`,
		companyID, roleID, label).Scan(&taken)
	if err == nil && taken {
		return ErrRoleTaken
	}
	return err
}

func permStrings(perms []rbac.Perm) []string {
	out := make([]string, len(perms))
	for i, p := range perms {
		out[i] = p.String()
	}
	slices.Sort(out)
	return out
}

// CreateRole membuat peran baru milik perusahaan dengan izin pilihan.
func (s *Service) CreateRole(ctx context.Context, actor auth.Principal, in RoleDefInput) (Role, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 2 || n > 50 {
		return Role{}, &InputError{Fields: map[string]string{"name": "2–50 karakter"}}
	}
	if strings.EqualFold(in.Name, "owner") {
		return Role{}, ErrOwnerRole
	}
	perms, err := parsePerms(in.Permissions)
	if err != nil {
		return Role{}, err
	}
	if err := checkGrant(actor, perms); err != nil {
		return Role{}, err
	}
	r := Role{Name: in.Name, Label: in.Name, Permissions: permStrings(perms)}
	err = db.WithCompany(ctx, s.pool, actor.CompanyID, func(tx pgx.Tx) error {
		if err := checkLabel(ctx, tx, actor.CompanyID, uuid.Nil, in.Name); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO roles (company_id, name) VALUES ($1,$2) RETURNING id`, actor.CompanyID, in.Name).Scan(&r.ID)
		if isUnique(err) {
			return ErrRoleTaken
		}
		if err != nil {
			return err
		}
		if err := replacePerms(ctx, tx, actor.CompanyID, r.ID, perms); err != nil {
			return err
		}
		return activity.Log(ctx, tx, actor.CompanyID, &actor.AccountID, "role.create", "role", r.ID.String(),
			map[string]any{"name": r.Name, "permissions": r.Permissions})
	})
	return r, err
}

// UpdateRole mengganti izin dan nama tampilan peran. owner dan peran milik pengubah sendiri tidak bisa diubah.
func (s *Service) UpdateRole(ctx context.Context, actor auth.Principal, id uuid.UUID, in RoleDefInput) (Role, error) {
	perms, err := parsePerms(in.Permissions)
	if err != nil {
		return Role{}, err
	}
	in.Label = strings.TrimSpace(in.Label)
	if n := len([]rune(in.Label)); n == 1 || n > 50 {
		return Role{}, &InputError{Fields: map[string]string{"label": "2–50 karakter"}}
	}
	r := Role{ID: id, Permissions: permStrings(perms)}
	err = db.WithCompany(ctx, s.pool, actor.CompanyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT name, COALESCE(label, name), is_system FROM roles WHERE company_id=$1 AND id=$2 FOR UPDATE`, actor.CompanyID, id).Scan(&r.Name, &r.Label, &r.IsSystem)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		}
		if err != nil {
			return err
		}
		if r.Name == "owner" {
			return ErrOwnerRole
		}
		if strings.EqualFold(r.Name, actor.Role) {
			return ErrSelfRole
		}
		if in.Label != "" && in.Label != r.Label {
			if err := checkLabel(ctx, tx, actor.CompanyID, id, in.Label); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE roles SET label=$3 WHERE company_id=$1 AND id=$2`, actor.CompanyID, id, in.Label); err != nil {
				return err
			}
			r.Label = in.Label
		}
		old := map[rbac.Perm]bool{}
		rows, err := tx.Query(ctx, `SELECT module, action FROM role_permissions WHERE company_id=$1 AND role_id=$2`, actor.CompanyID, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var p rbac.Perm
			if err := rows.Scan(&p.Module, &p.Action); err != nil {
				rows.Close()
				return err
			}
			old[p] = true
		}
		rows.Close()
		added := []rbac.Perm{}
		for _, p := range perms {
			if !old[p] {
				added = append(added, p)
			}
		}
		if err := checkGrant(actor, added); err != nil {
			return err
		}
		if err := replacePerms(ctx, tx, actor.CompanyID, id, perms); err != nil {
			return err
		}
		return activity.Log(ctx, tx, actor.CompanyID, &actor.AccountID, "role.update", "role", id.String(),
			map[string]any{"name": r.Name, "label": r.Label, "permissions": r.Permissions})
	})
	return r, err
}

// DeleteRole menghapus peran buatan (bukan peran sistem) yang tidak dipakai anggota maupun alur approval.
func (s *Service) DeleteRole(ctx context.Context, actor auth.Principal, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, actor.CompanyID, func(tx pgx.Tx) error {
		var name string
		var system, used bool
		err := tx.QueryRow(ctx, `SELECT name, is_system,
			EXISTS (SELECT 1 FROM company_members WHERE company_id=$1 AND role_id=$2)
			OR EXISTS (SELECT 1 FROM approval_flow_steps WHERE company_id=$1 AND approver_role=roles.name)
			FROM roles WHERE company_id=$1 AND id=$2 FOR UPDATE`, actor.CompanyID, id).Scan(&name, &system, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		}
		if err != nil {
			return err
		}
		if system {
			return ErrRoleLocked
		}
		if used {
			return ErrRoleInUse
		}
		if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE company_id=$1 AND id=$2`, actor.CompanyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, actor.CompanyID, &actor.AccountID, "role.delete", "role", id.String(), map[string]any{"name": name})
	})
}
