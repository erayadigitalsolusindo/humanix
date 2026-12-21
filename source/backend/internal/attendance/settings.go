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
	// Denda keterlambatan (rupiah): per kejadian telat + per menit telat; 0 = tidak ada denda. Dipotong payroll bulanan.
	LateFinePerEvent  int64 `json:"late_fine_per_event"`
	LateFinePerMinute int64 `json:"late_fine_per_minute"`
	// AutoCheckout: worker menutup presensi yang lupa pulang (lihat AutoCheckout).
	AutoCheckout             bool `json:"auto_checkout"`
	AutoCheckoutGraceMinutes int  `json:"auto_checkout_grace_minutes"`
	MaxWorkHours             int  `json:"max_work_hours"`
}

var DefaultSettings = Settings{FaceThreshold: FaceThreshold, AutoCheckoutGraceMinutes: 60, MaxWorkHours: 12}

const settingsCols = `face_required, face_threshold::float8, late_fine_per_event, late_fine_per_minute, auto_checkout, auto_checkout_grace_minutes, max_work_hours`

func settingsDest(st *Settings) []any {
	return []any{&st.FaceRequired, &st.FaceThreshold, &st.LateFinePerEvent, &st.LateFinePerMinute, &st.AutoCheckout, &st.AutoCheckoutGraceMinutes, &st.MaxWorkHours}
}

// loadSettingsTx membaca pengaturan di dalam transaksi; baris kosong = DefaultSettings.
func loadSettingsTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (Settings, error) {
	out := DefaultSettings
	err := tx.QueryRow(ctx, `SELECT `+settingsCols+` FROM attendance_settings WHERE company_id=$1`, companyID).Scan(settingsDest(&out)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultSettings, nil
	}
	return out, err
}

var ErrFaceNotEnrolled = errors.New("wajah belum terdaftar")

func (s *Service) GetSettings(ctx context.Context, companyID uuid.UUID) (Settings, error) {
	var out Settings
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		out, err = loadSettingsTx(ctx, tx, companyID)
		return err
	})
	return out, err
}

func (s *Service) SetSettings(ctx context.Context, companyID, accountID uuid.UUID, in Settings) (Settings, error) {
	if in.AutoCheckoutGraceMinutes == 0 && in.MaxWorkHours == 0 {
		// Klien lama yang hanya mengirim pengaturan wajah: pakai default pulang otomatis.
		in.AutoCheckoutGraceMinutes, in.MaxWorkHours = DefaultSettings.AutoCheckoutGraceMinutes, DefaultSettings.MaxWorkHours
	}
	fields := map[string]string{}
	if in.FaceThreshold < 0.2 || in.FaceThreshold > 0.9 {
		fields["face_threshold"] = "antara 0,2 dan 0,9"
	}
	if in.LateFinePerEvent < 0 {
		fields["late_fine_per_event"] = "tidak boleh negatif"
	}
	if in.LateFinePerMinute < 0 {
		fields["late_fine_per_minute"] = "tidak boleh negatif"
	}
	if in.AutoCheckoutGraceMinutes < 0 || in.AutoCheckoutGraceMinutes > 720 {
		fields["auto_checkout_grace_minutes"] = "antara 0 dan 720 menit"
	}
	if in.MaxWorkHours < 1 || in.MaxWorkHours > 24 {
		fields["max_work_hours"] = "antara 1 dan 24 jam"
	}
	if len(fields) > 0 {
		return Settings{}, &InputError{Fields: fields}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_settings (company_id, face_required, face_threshold, late_fine_per_event, late_fine_per_minute, auto_checkout, auto_checkout_grace_minutes, max_work_hours)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (company_id) DO UPDATE SET face_required=EXCLUDED.face_required, face_threshold=EXCLUDED.face_threshold,
				late_fine_per_event=EXCLUDED.late_fine_per_event, late_fine_per_minute=EXCLUDED.late_fine_per_minute, auto_checkout=EXCLUDED.auto_checkout,
				auto_checkout_grace_minutes=EXCLUDED.auto_checkout_grace_minutes, max_work_hours=EXCLUDED.max_work_hours, updated_at=now()`,
			companyID, in.FaceRequired, in.FaceThreshold, in.LateFinePerEvent, in.LateFinePerMinute, in.AutoCheckout, in.AutoCheckoutGraceMinutes, in.MaxWorkHours); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.settings.set", "attendance_settings", companyID.String(), in)
	})
	if err != nil {
		return Settings{}, err
	}
	return in, nil
}
