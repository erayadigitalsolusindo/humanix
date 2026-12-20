-- +goose Up
-- Inbox webhook lintas tenant (hanya diakses koneksi pemilik). Idempotensi per X-Siak-Delivery.
CREATE TABLE webhook_inbox (
  delivery_id  text PRIMARY KEY,
  provider     text NOT NULL DEFAULT 'ias',
  event        text NOT NULL,
  ref          text NOT NULL DEFAULT '',
  received_at  timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz
);

-- Tanpa policy: role aplikasi (eraya_hr_app) tidak boleh membaca/menulis langsung.
ALTER TABLE webhook_inbox ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE webhook_inbox;
