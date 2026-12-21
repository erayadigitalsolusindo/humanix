package directory

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/validate"
)

// checkAssignable: peran owner hanya lahir dari bootstrap/buat perusahaan, tidak lewat API anggota.
func checkAssignable(role string) error {
	if strings.EqualFold(role, "owner") {
		return ErrOwnerRole
	}
	return nil
}

// checkRoleChange: aturan ubah peran (bukan diri sendiri, bukan owner, tidak menjadikan owner).
func checkRoleChange(actor, target uuid.UUID, currentRole, newRole string) error {
	if actor == target {
		return ErrSelfRole
	}
	if strings.EqualFold(currentRole, "owner") {
		return ErrOwnerRole
	}
	return checkAssignable(newRole)
}

// roleID mencari peran milik perusahaan (nama tanpa beda huruf besar); tidak ada = galat input.
func roleID(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, name string) (uuid.UUID, string, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id, name FROM roles WHERE company_id = $1 AND lower(name) = lower($2)`, companyID, name).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", &InputError{Fields: map[string]string{"role": "peran tidak dikenal"}}
	}
	return id, name, err
}

// CreateMember menambah anggota perusahaan aktif. Email yang sudah punya akun hanya ditambah
// keanggotaannya (nama & kata sandi lama tidak diubah).
func (s *Service) CreateMember(ctx context.Context, companyID, actorID uuid.UUID, in MemberInput) (Member, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	in.Role = strings.TrimSpace(in.Role)
	e := validate.Errors{}
	validate.Required(e, "email", in.Email)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	validate.Required(e, "role", in.Role)
	validate.MaxLen(e, "name", in.Name, 200)
	if !e.OK() {
		return Member{}, &InputError{Fields: e}
	}
	if err := checkAssignable(in.Role); err != nil {
		return Member{}, err
	}

	m := Member{Email: in.Email}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		if m.RoleID, m.Role, err = roleID(ctx, tx, companyID, in.Role); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT id, name, email FROM accounts WHERE lower(email) = $1`, in.Email).Scan(&m.AccountID, &m.Name, &m.Email)
		newAccount := errors.Is(err, pgx.ErrNoRows)
		switch {
		case newAccount:
			e := validate.Errors{}
			validate.Required(e, "name", in.Name)
			if len(in.Password) < 8 {
				e.Add("password", "minimal 8 karakter")
			}
			if !e.OK() {
				return &InputError{Fields: e}
			}
			hash, err := crypto.HashPassword(in.Password)
			if err != nil {
				return err
			}
			m.Name = in.Name
			if err := tx.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1, $2, $3) RETURNING id`,
				in.Email, in.Name, hash).Scan(&m.AccountID); err != nil {
				return err
			}
		case err != nil:
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, account_id, role)
			SELECT organization_id, $2, 'member' FROM companies WHERE id = $1
			ON CONFLICT DO NOTHING`, companyID, m.AccountID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1, $2, $3) RETURNING created_at`,
			companyID, m.AccountID, m.RoleID).Scan(&m.JoinedAt)
		if isUnique(err) {
			return ErrAlreadyMember
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "member.create", "account", m.AccountID.String(),
			map[string]any{"email": m.Email, "role": m.Role, "new_account": newAccount})
	})
	return m, err
}

// UpdateMemberRole mengganti peran anggota perusahaan aktif.
func (s *Service) UpdateMemberRole(ctx context.Context, companyID, actorID, accountID uuid.UUID, in RoleInput) (Member, error) {
	in.Role = strings.TrimSpace(in.Role)
	if in.Role == "" {
		return Member{}, &InputError{Fields: map[string]string{"role": "wajib diisi"}}
	}
	m := Member{AccountID: accountID}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var current string
		err := tx.QueryRow(ctx, `SELECT a.name, a.email, r.name, a.email_verified_at IS NOT NULL, cm.created_at
			FROM company_members cm
			JOIN accounts a ON a.id = cm.account_id
			JOIN roles r ON r.id = cm.role_id
			WHERE cm.company_id = $1 AND cm.account_id = $2
			FOR UPDATE OF cm`, companyID, accountID).Scan(&m.Name, &m.Email, &current, &m.EmailVerified, &m.JoinedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		if err := checkRoleChange(actorID, accountID, current, in.Role); err != nil {
			return err
		}
		if m.RoleID, m.Role, err = roleID(ctx, tx, companyID, in.Role); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE company_members SET role_id = $3 WHERE company_id = $1 AND account_id = $2`,
			companyID, accountID, m.RoleID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "member.role", "account", accountID.String(),
			map[string]any{"from": current, "to": m.Role})
	})
	return m, err
}

// memberForUpdate memastikan akun adalah anggota perusahaan aktif dan mengembalikan datanya.
func memberForUpdate(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (Member, string, error) {
	m := Member{AccountID: accountID}
	var role string
	err := tx.QueryRow(ctx, `SELECT a.name, a.email, r.name, a.email_verified_at IS NOT NULL, cm.created_at
		FROM company_members cm
		JOIN accounts a ON a.id = cm.account_id
		JOIN roles r ON r.id = cm.role_id
		WHERE cm.company_id = $1 AND cm.account_id = $2
		FOR UPDATE OF cm`, companyID, accountID).Scan(&m.Name, &m.Email, &role, &m.EmailVerified, &m.JoinedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, "", ErrMemberNotFound
	}
	return m, role, err
}

// SetMemberPassword mengganti kata sandi anggota oleh HR (tanpa email). Sesi anggota itu dicabut.
func (s *Service) SetMemberPassword(ctx context.Context, companyID, actorID, accountID uuid.UUID, in PasswordInput) error {
	if len(in.Password) < 8 {
		return &InputError{Fields: map[string]string{"password": "minimal 8 karakter"}}
	}
	hash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		_, role, err := memberForUpdate(ctx, tx, companyID, accountID)
		if err != nil {
			return err
		}
		if strings.EqualFold(role, "owner") {
			return ErrOwnerRole
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2, updated_at = now() WHERE id = $1`, accountID, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL`, accountID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "member.password", "account", accountID.String(), nil)
	})
}

// VerifyMemberEmail menandai email anggota terverifikasi secara manual oleh HR.
func (s *Service) VerifyMemberEmail(ctx context.Context, companyID, actorID, accountID uuid.UUID) (Member, error) {
	var m Member
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		if m, _, err = memberForUpdate(ctx, tx, companyID, accountID); err != nil {
			return err
		}
		if m.EmailVerified {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET email_verified_at = now(), updated_at = now() WHERE id = $1`, accountID); err != nil {
			return err
		}
		m.EmailVerified = true
		return activity.Log(ctx, tx, companyID, &actorID, "member.email.verify", "account", accountID.String(), nil)
	})
	return m, err
}
