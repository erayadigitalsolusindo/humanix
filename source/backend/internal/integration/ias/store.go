package ias

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

// InputError adalah galat validasi input kredensial IAS.
type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

// Status adalah ringkasan kredensial aktif untuk UI; secret tidak pernah dikembalikan.
type Status struct {
	Configured    bool       `json:"configured"`
	Source        string     `json:"source"` // db | env | none
	BaseURL       string     `json:"base_url"`
	KeyID         string     `json:"key_id"`
	HasSecret     bool       `json:"has_secret"`
	EnvConfigured bool       `json:"env_configured"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

// CredentialInput adalah isi form kredensial IAS. Secret kosong saat update = pertahankan secret lama.
type CredentialInput struct {
	BaseURL string `json:"base_url"`
	KeyID   string `json:"key_id"`
	Secret  string `json:"secret"`
}

// Store menyimpan kredensial IAS per perusahaan di database (terenkripsi) dengan fallback ke environment.
type Store struct {
	pool *pgxpool.Pool
	key  []byte // 32 byte SECRET_KEY server untuk Seal/Open
	env  Config
}

func NewStore(pool *pgxpool.Pool, key []byte, env Config) *Store {
	env.BaseURL = strings.TrimRight(strings.TrimSpace(env.BaseURL), "/")
	return &Store{pool: pool, key: key, env: env}
}

func (s *Store) readRow(ctx context.Context, companyID uuid.UUID) (baseURL, keyID string, secretEnc []byte, updatedAt time.Time, found bool, err error) {
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT base_url, key_id, secret_enc, updated_at FROM ias_credentials WHERE company_id=$1`, companyID).
			Scan(&baseURL, &keyID, &secretEnc, &updatedAt)
		return e
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, time.Time{}, false, nil
	}
	if err != nil {
		return "", "", nil, time.Time{}, false, err
	}
	return baseURL, keyID, secretEnc, updatedAt, true, nil
}

// ClientFor mengembalikan klien IAS untuk perusahaan: kredensial DB bila ada, jika tidak dari environment.
func (s *Store) ClientFor(ctx context.Context, companyID uuid.UUID) (*Client, error) {
	if companyID != uuid.Nil {
		base, keyID, enc, _, found, err := s.readRow(ctx, companyID)
		if err != nil {
			return nil, err
		}
		if found {
			secret, err := crypto.Open(s.key, enc)
			if err != nil {
				return nil, fmt.Errorf("buka secret IAS: %w", err)
			}
			return New(Config{BaseURL: base, KeyID: keyID, Secret: string(secret)}), nil
		}
		if ok, err := s.envAllowed(ctx, companyID); err != nil {
			return nil, err
		} else if !ok {
			return New(Config{}), nil
		}
	}
	return New(s.env), nil
}

// envAllowed: kredensial environment menunjuk satu perusahaan IAS, jadi tidak berlaku untuk perusahaan yang ditambah kemudian.
func (s *Store) envAllowed(ctx context.Context, companyID uuid.UUID) (ok bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT ias_env FROM companies WHERE id = $1`, companyID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return
}

// Status mengembalikan status kredensial aktif tanpa membuka secret.
func (s *Store) Status(ctx context.Context, companyID uuid.UUID) (Status, error) {
	if companyID != uuid.Nil {
		base, keyID, enc, updatedAt, found, err := s.readRow(ctx, companyID)
		if err != nil {
			return Status{}, err
		}
		if found {
			return Status{
				Configured:    base != "" && keyID != "" && len(enc) > 0,
				Source:        "db",
				BaseURL:       base,
				KeyID:         keyID,
				HasSecret:     len(enc) > 0,
				EnvConfigured: s.env.BaseURL != "" && s.env.KeyID != "" && s.env.Secret != "",
				UpdatedAt:     &updatedAt,
			}, nil
		}
		if ok, err := s.envAllowed(ctx, companyID); err != nil || !ok {
			return Status{Source: "none"}, err
		}
	}
	st := Status{BaseURL: s.env.BaseURL, KeyID: s.env.KeyID, HasSecret: s.env.Secret != "", Source: "none"}
	st.Configured = st.HasSecret
	st.EnvConfigured = st.Configured && st.BaseURL != ""
	if st.Configured {
		st.Source = "env"
	}
	return st, nil
}

// Save menyimpan kredensial IAS perusahaan (secret dienkripsi). Secret kosong = pakai secret lama.
func (s *Store) Save(ctx context.Context, companyID, accountID uuid.UUID, in CredentialInput) (Status, error) {
	fields := map[string]string{}
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	keyID := strings.TrimSpace(in.KeyID)
	secret := strings.TrimSpace(in.Secret)
	if base == "" {
		fields["base_url"] = "wajib diisi"
	} else if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		fields["base_url"] = "harus URL http/https yang valid"
	}
	if keyID == "" {
		fields["key_id"] = "wajib diisi"
	}
	if len(fields) > 0 {
		return Status{}, &InputError{Fields: fields}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		enc := []byte(nil)
		if secret != "" {
			var err error
			enc, err = crypto.Seal(s.key, []byte(secret))
			if err != nil {
				return err
			}
		} else {
			if err := tx.QueryRow(ctx, `SELECT secret_enc FROM ias_credentials WHERE company_id=$1`, companyID).Scan(&enc); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return &InputError{Fields: map[string]string{"secret": "wajib diisi"}}
				}
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ias_credentials (company_id, base_url, key_id, secret_enc, updated_by, updated_at)
			VALUES ($1,$2,$3,$4,$5,now())
			ON CONFLICT (company_id) DO UPDATE SET base_url=EXCLUDED.base_url, key_id=EXCLUDED.key_id, secret_enc=EXCLUDED.secret_enc, updated_by=EXCLUDED.updated_by, updated_at=now()`,
			companyID, base, keyID, enc, accountID); err != nil {
			return err
		}
		// Kredensial bisa menunjuk perusahaan IAS lain: tautannya diperiksa ulang.
		if _, err := tx.Exec(ctx, `UPDATE companies SET ias_sync_pending = true WHERE id = $1 AND ias_id IS NOT NULL`, companyID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "integration.ias.save", "ias_credentials", companyID.String(), map[string]any{"base_url": base, "key_id": keyID, "secret_changed": secret != ""})
	})
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx, companyID)
}

// LogRolePermissions mencatat perubahan izin peran IAS yang sudah diterima IAS.
func (s *Store) LogRolePermissions(ctx context.Context, companyID, accountID uuid.UUID, role string, perms []Perm) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return activity.Log(ctx, tx, companyID, &accountID, "integration.ias.role_permissions", "ias_role", role, map[string]any{"permissions": perms})
	})
}

// Delete menghapus kredensial DB perusahaan; kredensial environment kembali dipakai bila ada.
func (s *Store) Delete(ctx context.Context, companyID, accountID uuid.UUID) (Status, error) {
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM ias_credentials WHERE company_id=$1`, companyID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		// Putus dari IAS. Bukunya tetap ada dan tertaut lagi ke perusahaan yang sama bila IAS diaktifkan ulang.
		if _, err := tx.Exec(ctx, `UPDATE companies SET ias_id = NULL, ias_sync_pending = false, ias_sync_error = NULL WHERE id = $1`, companyID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "integration.ias.delete", "ias_credentials", companyID.String(), nil)
	})
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx, companyID)
}
