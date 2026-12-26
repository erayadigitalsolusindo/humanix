-- +goose Up
-- chat_pending: belum diteruskan ke Bot HR di EraChat (cmd/worker). Notifikasi yang sudah ada tidak ikut dikirim.
ALTER TABLE notifications ADD COLUMN chat_pending boolean NOT NULL DEFAULT false;
ALTER TABLE notifications ALTER COLUMN chat_pending SET DEFAULT true;
CREATE INDEX notifications_chat_idx ON notifications (company_id, created_at) WHERE chat_pending;

-- +goose Down
DROP INDEX notifications_chat_idx;
ALTER TABLE notifications DROP COLUMN chat_pending;
