package attendance

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
)

// Settings: pengaturan presensi per perusahaan.
type Settings struct {
	// FaceRequired: semua karyawan wajib verifikasi wajah; yang belum daftar wajah ditolak (HR-ATT-012).
	FaceRequired bool `json:"face_required"`
	// FaceThreshold: ambang cosine SFace; naikkan bila wajah orang lain lolos, turunkan bila pemilik sering ditolak.
	FaceThreshold float64 `json:"face_threshold"`
}

var DefaultSettings = Settings{FaceThreshold: FaceThreshold}

var ErrFaceNotEnrolled = errors.New("wajah belum terdaftar")

func (s *Service) GetSettings(ctx context.Context, companyID uuid.UUID) (Settings, error) {
	out := DefaultSettings
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT face_required, face_threshold::float8 FROM attendance_settings WHERE company_id=$1`, companyID).
			Scan(&out.FaceRequired, &out.FaceThreshold)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

func (s *Service) SetSettings(ctx context.Context, companyID, accountID uuid.UUID, in Settings) (Settings, error) {
	if in.FaceThreshold < 0.2 || in.FaceThreshold > 0.9 {
		return Settings{}, &InputError{Fields: map[string]string{"face_threshold": "antara 0,2 dan 0,9"}}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_settings (company_id, face_required, face_threshold) VALUES ($1,$2,$3)
			ON CONFLICT (company_id) DO UPDATE SET face_required=EXCLUDED.face_required, face_threshold=EXCLUDED.face_threshold, updated_at=now()`,
			companyID, in.FaceRequired, in.FaceThreshold); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.settings.set", "attendance_settings", companyID.String(),
			map[string]any{"face_required": in.FaceRequired, "face_threshold": in.FaceThreshold})
	})
	if err != nil {
		return Settings{}, err
	}
	return in, nil
}
