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
)

// ErrNotOwner: reset dari server hanya untuk pemilik; akun lain direset lewat Anggota & Peran.
var ErrNotOwner = errors.New("email atau username itu bukan akun pemilik")

// OwnerEmails: email semua pemilik organisasi, untuk operator server yang lupa akunnya.
func (s *Service) OwnerEmails(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT a.email FROM accounts a JOIN memberships m ON m.account_id = a.id
		WHERE m.role = 'owner' ORDER BY a.email`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ResetOwnerPassword mengganti kata sandi pemilik yang terkunci dan mencabut semua sesinya. Hanya dipanggil cmd/bootstrap di server.
// Logout IAS dikirim cmd/worker, yang memproses sesi tercabut tiap 5 menit.
func (s *Service) ResetOwnerPassword(ctx context.Context, login, password string) error {
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return err
	}
	var accountID, companyID uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT a.id, c.id FROM accounts a
		JOIN memberships m ON m.account_id = a.id AND m.role = 'owner'
		JOIN companies c ON c.organization_id = m.organization_id
		WHERE lower(a.email) = $1 OR a.username = $1 ORDER BY c.created_at LIMIT 1`,
		strings.ToLower(strings.TrimSpace(login))).Scan(&accountID, &companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotOwner
	}
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2, updated_at = now() WHERE id = $1`, accountID, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL`, accountID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, nil, "owner.password.reset", "account", accountID.String(), map[string]any{"source": "server"})
	})
}
