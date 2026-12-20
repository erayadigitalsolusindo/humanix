// Package activity menulis log aktivitas append-only ke activity_log.
package activity

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Log menulis satu baris activity_log di dalam transaksi yang sama dengan mutasinya.
// actor nil berarti sistem. Tabel activity_log hanya boleh INSERT/SELECT.
func Log(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, actor *uuid.UUID, action, entityType, entityID string, detail any) error {
	raw := "{}"
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		raw = string(b)
	}
	_, err := tx.Exec(ctx, `INSERT INTO activity_log (company_id, actor_account_id, action, entity_type, entity_id, detail)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6::jsonb)`,
		companyID, actor, action, entityType, entityID, raw)
	return err
}
