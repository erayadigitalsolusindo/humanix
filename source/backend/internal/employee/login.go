package employee

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

var (
	ErrUsernameTaken = errors.New("username sudah dipakai")
	ErrLoginLocked   = errors.New("akun login ini hanya bisa diubah lewat menu Anggota")
	ErrAccountLinked = errors.New("akun sudah tertaut ke karyawan lain")
)

var usernameRe = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)

const placeholderDomain = auth.PlaceholderDomain

// LoginInfo adalah akun login yang tertaut ke karyawan (kosong bila belum ada).
type LoginInfo struct {
	AccountID *uuid.UUID `json:"account_id"`
	Username  string     `json:"username"`
	Email     string     `json:"email"`
	Role      string     `json:"role"`
	RoleLabel string     `json:"role_label"` // nama tampilan peran
}

// LoginInput: username wajib saat akun dibuat; password kosong = tidak diubah (wajib saat akun dibuat).
type LoginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// GetLogin mengembalikan akun login karyawan.
func (s *Service) GetLogin(ctx context.Context, companyID, id uuid.UUID) (LoginInfo, error) {
	var li LoginInfo
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT e.account_id, COALESCE(a.username,''),
				CASE WHEN a.email LIKE '%'||$3 THEN '' ELSE COALESCE(a.email,'') END, COALESCE(r.name,''), COALESCE(r.label,r.name,'')
			FROM employees e
			LEFT JOIN accounts a ON a.id = e.account_id
			LEFT JOIN company_members cm ON cm.company_id = e.company_id AND cm.account_id = e.account_id
			LEFT JOIN roles r ON r.id = cm.role_id
			WHERE e.company_id=$1 AND e.id=$2`, companyID, id, placeholderDomain).Scan(&li.AccountID, &li.Username, &li.Email, &li.Role, &li.RoleLabel)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return li, ErrNotFound
	}
	return li, err
}

// SetLogin membuat atau mengubah akun login karyawan (username + kata sandi, tanpa email).
// Akun baru menjadi anggota perusahaan dengan peran "employee". Akun yang sudah ada berperan selain
// "employee" hanya boleh diubah oleh pemegang members:edit; akun owner tidak pernah. Ganti sandi akun
// ber-akses IAS butuh app_access:edit (auth.ErrAppAccess).
func (s *Service) SetLogin(ctx context.Context, companyID, actorID, id uuid.UUID, canManageMembers bool, in LoginInput) (LoginInfo, error) {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	if in.Username != "" && !usernameRe.MatchString(in.Username) {
		return LoginInfo{}, &InputError{Fields: map[string]string{"username": "3–50 karakter: huruf kecil, angka, titik, minus, garis bawah"}}
	}
	if in.Password != "" && len(in.Password) < 8 {
		return LoginInfo{}, &InputError{Fields: map[string]string{"password": "minimal 8 karakter"}}
	}
	var hash string
	if in.Password != "" {
		var err error
		if hash, err = crypto.HashPassword(in.Password); err != nil {
			return LoginInfo{}, err
		}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var accountID *uuid.UUID
		var status, name string
		err := tx.QueryRow(ctx, `SELECT account_id, status, name FROM employees WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&accountID, &status, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrInactive
		}
		created := accountID == nil
		if created {
			e := map[string]string{}
			if in.Username == "" {
				e["username"] = "wajib diisi"
			}
			if in.Password == "" {
				e["password"] = "wajib diisi"
			}
			if len(e) > 0 {
				return &InputError{Fields: e}
			}
			var newID uuid.UUID
			err := tx.QueryRow(ctx, `INSERT INTO accounts (email, name, username, password_hash) VALUES ($1,$2,$3,$4) RETURNING id`,
				in.Username+placeholderDomain, name, in.Username, hash).Scan(&newID)
			if isUnique(err) {
				return ErrUsernameTaken
			}
			if err != nil {
				return err
			}
			accountID = &newID
			if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, account_id, role)
				SELECT organization_id, $2, 'member' FROM companies WHERE id = $1 ON CONFLICT DO NOTHING`, companyID, newID); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
				SELECT $1, $2, id FROM roles WHERE company_id=$1 AND name='employee'`, companyID, newID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return errors.New("peran employee tidak ada di perusahaan")
			}
			if _, err := tx.Exec(ctx, `UPDATE employees SET account_id=$3, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, id, newID); err != nil {
				return err
			}
		} else {
			var role string
			var roleID uuid.UUID
			err := tx.QueryRow(ctx, `SELECT r.name, r.id FROM company_members cm JOIN roles r ON r.id=cm.role_id
				WHERE cm.company_id=$1 AND cm.account_id=$2`, companyID, *accountID).Scan(&role, &roleID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if role == "owner" || (role != "employee" && !canManageMembers) {
				return ErrLoginLocked
			}
			if role != "employee" && role != "" {
				if err := auth.GuardRole(ctx, tx, companyID, actorID, roleID); err != nil {
					return err
				}
			}
			if in.Username != "" {
				if err := auth.GuardShared(ctx, tx, companyID, actorID, *accountID); err != nil {
					return err
				}
			}
			if in.Username != "" {
				_, err := tx.Exec(ctx, `UPDATE accounts SET username=$2,
					email = CASE WHEN email LIKE '%'||$3 THEN $2||$3 ELSE email END, updated_at=now() WHERE id=$1`,
					*accountID, in.Username, placeholderDomain)
				if isUnique(err) {
					return ErrUsernameTaken
				}
				if err != nil {
					return err
				}
				if err := auth.ResendIAS(ctx, tx, *accountID); err != nil {
					return err
				}
			}
			if hash != "" {
				if err := auth.GuardTakeover(ctx, tx, companyID, actorID, *accountID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash=$2, updated_at=now() WHERE id=$1`, *accountID, hash); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, *accountID); err != nil {
					return err
				}
			}
		}
		return activity.Log(ctx, tx, companyID, &actorID, "employee.login.set", "employee", id.String(),
			map[string]any{"account_id": *accountID, "created": created, "username": in.Username, "password_changed": hash != ""})
	})
	if err != nil {
		return LoginInfo{}, err
	}
	return s.GetLogin(ctx, companyID, id)
}

// LoginAccount adalah akun anggota perusahaan yang belum tertaut ke karyawan mana pun.
type LoginAccount struct {
	AccountID uuid.UUID `json:"account_id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	RoleLabel string    `json:"role_label"`
}

// LoginAccounts mendaftar akun Anggota & Peran yang bisa dipilih sebagai akun login karyawan.
func (s *Service) LoginAccounts(ctx context.Context, companyID uuid.UUID) (items []LoginAccount, err error) {
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.name, COALESCE(a.username,''),
				CASE WHEN a.email LIKE '%'||$2 THEN '' ELSE a.email END, COALESCE(r.label, r.name)
			FROM company_members cm JOIN accounts a ON a.id = cm.account_id JOIN roles r ON r.id = cm.role_id
			WHERE cm.company_id = $1 AND NOT EXISTS (SELECT 1 FROM employees e WHERE e.company_id = $1 AND e.account_id = a.id)
			ORDER BY a.name, a.id`, companyID, placeholderDomain)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[LoginAccount])
		return err
	})
	return
}

// LinkLogin menautkan karyawan ke akun anggota yang sudah ada (nil = lepas tautan). Akun, sandi, dan perannya tidak
// berubah. Tautan membuka data pribadi & slip gaji karyawan, jadi akun lama maupun baru yang ber-akses IAS atau
// app_access:edit (termasuk owner) hanya boleh dipindah pemegang app_access:edit (auth.ErrAppAccess).
func (s *Service) LinkLogin(ctx context.Context, companyID, actorID, id uuid.UUID, target *uuid.UUID) (LoginInfo, error) {
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var current *uuid.UUID
		var status string
		err := tx.QueryRow(ctx, `SELECT account_id, status FROM employees WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&current, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if current != nil {
			if err := auth.GuardAccount(ctx, tx, companyID, actorID, *current); err != nil {
				return err
			}
		}
		if target != nil {
			if status != "active" {
				return ErrInactive
			}
			// Baris anggota dikunci agar satu akun tidak tertaut ke dua karyawan oleh permintaan bersamaan.
			err := tx.QueryRow(ctx, `SELECT 1 FROM company_members WHERE company_id=$1 AND account_id=$2 FOR UPDATE`, companyID, *target).Scan(new(int))
			if errors.Is(err, pgx.ErrNoRows) {
				return &InputError{Fields: map[string]string{"account_id": "bukan anggota perusahaan ini"}}
			}
			if err != nil {
				return err
			}
			if err := auth.GuardAccount(ctx, tx, companyID, actorID, *target); err != nil {
				return err
			}
			var linked bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND account_id=$2 AND id<>$3)`, companyID, *target, id).Scan(&linked); err != nil {
				return err
			}
			if linked {
				return ErrAccountLinked
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE employees SET account_id=$3, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, id, target); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "employee.login.link", "employee", id.String(), map[string]any{"from": current, "to": target})
	})
	if err != nil {
		return LoginInfo{}, err
	}
	return s.GetLogin(ctx, companyID, id)
}
