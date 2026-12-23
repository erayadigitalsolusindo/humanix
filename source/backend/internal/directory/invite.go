package directory

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/validate"
)

// HR-ORG-05: undangan anggota lewat email. Tautan berisi token acak (disimpan hash-nya), berlaku 7 hari, sekali pakai.

var (
	ErrInviteInvalid = errors.New("undangan tidak valid atau kedaluwarsa")
	ErrMailOff       = errors.New("SMTP belum dikonfigurasi")
	ErrWrongPassword = errors.New("kata sandi akun salah")
)

const InviteTTL = 7 * 24 * time.Hour

// SendFunc mengirim satu email (notify.Mailer.Send).
type SendFunc func(ctx context.Context, to, subject, body string) error

// SetInviteMailer memasang pengirim email undangan dan alamat web untuk tautannya.
func (s *Service) SetInviteMailer(send SendFunc, enabled bool, webBaseURL string) {
	if enabled {
		s.send = send
	}
	s.webBaseURL = strings.TrimRight(webBaseURL, "/")
}

type Invitation struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type InviteInput struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Invite membuat undangan dan mengirim tautannya. Undangan lama yang belum dipakai untuk email yang sama dibatalkan.
func (s *Service) Invite(ctx context.Context, companyID, actorID uuid.UUID, in InviteInput) (Invitation, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Role = strings.TrimSpace(in.Role)
	e := validate.Errors{}
	validate.Required(e, "email", in.Email)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	validate.Required(e, "role", in.Role)
	if !e.OK() {
		return Invitation{}, &InputError{Fields: e}
	}
	if err := checkAssignable(in.Role); err != nil {
		return Invitation{}, err
	}
	if s.send == nil {
		return Invitation{}, ErrMailOff
	}
	token, err := crypto.RandomToken(32)
	if err != nil {
		return Invitation{}, err
	}
	inv := Invitation{Email: in.Email}
	var companyName, roleLabel string
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var roleUUID uuid.UUID
		var err error
		if roleUUID, inv.Role, err = roleID(ctx, tx, companyID, actorID, in.Role); err != nil {
			return err
		}
		var member bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN accounts a ON a.id=m.account_id WHERE m.company_id=$1 AND lower(a.email)=$2)`,
			companyID, in.Email).Scan(&member); err != nil {
			return err
		}
		if member {
			return ErrAlreadyMember
		}
		if err := tx.QueryRow(ctx, `SELECT c.name, COALESCE(r.label, r.name) FROM companies c, roles r WHERE c.id=$1 AND r.id=$2`, companyID, roleUUID).Scan(&companyName, &roleLabel); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE member_invitations SET expires_at=now() WHERE company_id=$1 AND lower(email)=$2 AND accepted_at IS NULL AND expires_at > now()`,
			companyID, in.Email); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO member_invitations (company_id, email, role_id, token_hash, invited_by, expires_at)
			VALUES ($1,$2,$3,$4,$5, now() + $6::interval) RETURNING id, expires_at, created_at`,
			companyID, in.Email, roleUUID, crypto.HashToken(token), actorID, fmt.Sprintf("%d seconds", int(InviteTTL.Seconds()))).
			Scan(&inv.ID, &inv.ExpiresAt, &inv.CreatedAt); err != nil {
			return err
		}
		link := s.webBaseURL + "/invite#token=" + url.QueryEscape(token)
		body := fmt.Sprintf("Anda diundang bergabung ke %s di Eraya HR sebagai %s.\n\nTerima undangan:\n%s\n\n"+
			"Tautan berlaku 7 hari dan hanya bisa dipakai sekali. Abaikan email ini bila Anda tidak mengenal pengirimnya.", companyName, roleLabel, link)
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		// Kirim di dalam transaksi: gagal kirim = undangan tidak tersimpan.
		if err := s.send(sendCtx, in.Email, "Undangan bergabung ke "+companyName+" (Eraya HR)", body); err != nil {
			return fmt.Errorf("kirim undangan: %w", err)
		}
		return activity.Log(ctx, tx, companyID, &actorID, "member.invite", "member_invitation", inv.ID.String(), map[string]any{"email": in.Email, "role": inv.Role})
	})
	return inv, err
}

// ListInvitations: undangan yang belum dipakai dan belum kedaluwarsa.
func (s *Service) ListInvitations(ctx context.Context, companyID uuid.UUID) ([]Invitation, error) {
	out := []Invitation{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.id, i.email, r.name, i.expires_at, i.created_at FROM member_invitations i JOIN roles r ON r.id=i.role_id
			WHERE i.company_id=$1 AND i.accepted_at IS NULL AND i.expires_at > now() ORDER BY i.created_at DESC`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var i Invitation
			if err := rows.Scan(&i.ID, &i.Email, &i.Role, &i.ExpiresAt, &i.CreatedAt); err != nil {
				return err
			}
			out = append(out, i)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeInvitation membatalkan undangan yang belum dipakai.
func (s *Service) RevokeInvitation(ctx context.Context, companyID, actorID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE member_invitations SET expires_at=now() WHERE company_id=$1 AND id=$2 AND accepted_at IS NULL AND expires_at > now()`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInviteInvalid
		}
		return activity.Log(ctx, tx, companyID, &actorID, "member.invite.revoke", "member_invitation", id.String(), nil)
	})
}

// InvitationInfo: data undangan untuk halaman terima undangan (tanpa login).
type InvitationInfo struct {
	CompanyName   string `json:"company_name"`
	Email         string `json:"email"`
	Role          string `json:"role"`
	AccountExists bool   `json:"account_exists"`
}

type inviteRow struct {
	id, companyID, roleID uuid.UUID
	email                 string
}

// lookupInvite membaca undangan aktif dari hash token (tabel direktori, tanpa tenant).
func (s *Service) lookupInvite(ctx context.Context, token string) (inviteRow, error) {
	var r inviteRow
	err := s.pool.QueryRow(ctx, `SELECT id, company_id, role_id, email FROM member_invitations
		WHERE token_hash=$1 AND accepted_at IS NULL AND expires_at > now()`, crypto.HashToken(strings.TrimSpace(token))).Scan(&r.id, &r.companyID, &r.roleID, &r.email)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrInviteInvalid
	}
	return r, err
}

func (s *Service) InvitationInfo(ctx context.Context, token string) (InvitationInfo, error) {
	r, err := s.lookupInvite(ctx, token)
	if err != nil {
		return InvitationInfo{}, err
	}
	info := InvitationInfo{Email: r.email}
	err = db.WithCompany(ctx, s.pool, r.companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT c.name, COALESCE(ro.label, ro.name), EXISTS (SELECT 1 FROM accounts a WHERE lower(a.email)=$3)
			FROM companies c, roles ro WHERE c.id=$1 AND ro.id=$2`, r.companyID, r.roleID, r.email).Scan(&info.CompanyName, &info.Role, &info.AccountExists)
	})
	return info, err
}

type AcceptInput struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

// AcceptInvitation: email baru → akun dibuat (nama + sandi ≥ 8, email langsung terverifikasi karena tautan dari email);
// email yang sudah punya akun → wajib kata sandi akun itu (bukti pemilik). Lalu akun menjadi anggota dengan peran undangan.
func (s *Service) AcceptInvitation(ctx context.Context, in AcceptInput) error {
	r, err := s.lookupInvite(ctx, in.Token)
	if err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	return db.WithCompany(ctx, s.pool, r.companyID, func(tx pgx.Tx) error {
		// Kunci undangan agar dua penerimaan serentak tidak sama-sama lolos.
		tag, err := tx.Exec(ctx, `UPDATE member_invitations SET accepted_at=now() WHERE id=$1 AND accepted_at IS NULL AND expires_at > now()`, r.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInviteInvalid
		}
		var accountID uuid.UUID
		var hash *string
		err = tx.QueryRow(ctx, `SELECT id, password_hash FROM accounts WHERE lower(email)=$1`, r.email).Scan(&accountID, &hash)
		newAccount := errors.Is(err, pgx.ErrNoRows)
		switch {
		case newAccount:
			e := validate.Errors{}
			validate.Required(e, "name", in.Name)
			validate.MaxLen(e, "name", in.Name, 200)
			if len(in.Password) < 8 {
				e.Add("password", "minimal 8 karakter")
			}
			if !e.OK() {
				return &InputError{Fields: e}
			}
			h, err := crypto.HashPassword(in.Password)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash, email_verified_at) VALUES ($1,$2,$3,now()) RETURNING id`,
				r.email, in.Name, h).Scan(&accountID); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if hash == nil || !crypto.VerifyPassword(*hash, in.Password) {
				return ErrWrongPassword
			}
			// Membuka tautan dari email membuktikan kepemilikan email.
			if _, err := tx.Exec(ctx, `UPDATE accounts SET email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, accountID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, account_id, role)
			SELECT organization_id, $2, 'member' FROM companies WHERE id = $1 ON CONFLICT DO NOTHING`, r.companyID, accountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, r.companyID, accountID, r.roleID); err != nil {
			if isUnique(err) {
				return ErrAlreadyMember
			}
			return err
		}
		return activity.Log(ctx, tx, r.companyID, &accountID, "member.invite.accept", "member_invitation", r.id.String(),
			map[string]any{"email": r.email, "new_account": newAccount})
	})
}
