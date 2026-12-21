package attendance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

// staleAfter: posisi lebih lama dari ini dianggap sinyal hilang (aplikasi mengirim tiap ~5 menit).
const staleAfter = 15 * time.Minute

// LocationInput: titik lokasi berkala dari aplikasi selama jam kerja.
type LocationInput struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	AccuracyM float64 `json:"accuracy_m"`
	IsMocked  bool    `json:"is_mocked"`
}

// LivePosition: posisi terakhir satu karyawan yang sedang bekerja (sudah masuk, belum pulang).
type LivePosition struct {
	EmployeeID   uuid.UUID  `json:"employee_id"`
	Name         string     `json:"name"`
	Department   string     `json:"department"`
	CheckInAt    time.Time  `json:"check_in_at"`
	OnBreak      bool       `json:"on_break"`
	Latitude     *float64   `json:"latitude"`
	Longitude    *float64   `json:"longitude"`
	AccuracyM    *float64   `json:"accuracy_m"`
	CapturedAt   *time.Time `json:"captured_at"`
	LocationName string     `json:"location_name"`
	DistanceM    *float64   `json:"distance_m"`
	// Status: on_site (dalam radius lokasi) | off_site | stale (posisi > 15 mnt) | no_signal (belum ada posisi) | active (tanpa lokasi presensi).
	Status          string     `json:"status"`
	TrackingActive  bool       `json:"tracking_active"`
	TrackingSession *uuid.UUID `json:"tracking_session_id,omitempty"`
}

// openRecordSQL: catatan presensi yang sudah masuk dan belum pulang (24 jam terakhir, untuk shift lewat tengah malam).
const openRecordSQL = `r.check_in_at IS NOT NULL AND r.check_out_at IS NULL AND r.check_in_at > now() - interval '24 hours'`

// RecordLocation menyimpan posisi karyawan; ditolak bila belum absen masuk atau sudah pulang.
func (s *Service) RecordLocation(ctx context.Context, companyID, accountID uuid.UUID, in LocationInput) error {
	e := validate.Errors{}
	if in.Latitude < -90 || in.Latitude > 90 {
		e.Add("latitude", "harus antara -90 dan 90")
	}
	if in.Longitude < -180 || in.Longitude > 180 {
		e.Add("longitude", "harus antara -180 dan 180")
	}
	if in.AccuracyM < 0 {
		e.Add("accuracy_m", "tidak boleh negatif")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	if in.IsMocked {
		return ErrMockLocation
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_records r WHERE r.company_id=$1 AND r.employee_id=$2 AND `+openRecordSQL+`)`, companyID, ref.ID).Scan(&open); err != nil {
			return err
		}
		if !open {
			return ErrNotCheckedIn
		}
		if _, err := tx.Exec(ctx, `INSERT INTO location_pings (company_id, employee_id, latitude, longitude, accuracy_m) VALUES ($1,$2,$3,$4,$5)`,
			companyID, ref.ID, in.Latitude, in.Longitude, in.AccuracyM); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM location_pings WHERE company_id=$1 AND employee_id=$2 AND captured_at < now() - interval '30 days'`, companyID, ref.ID)
		return err
	})
}

// Live mengembalikan posisi terakhir semua karyawan yang sedang bekerja.
// shortcut: seluruh perusahaan untuk pemegang attendance:approve; saring per tim atasan bila diminta.
func (s *Service) Live(ctx context.Context, companyID uuid.UUID) ([]LivePosition, error) {
	locs, err := s.org.ActiveLocations(ctx, companyID)
	if err != nil {
		return nil, err
	}
	out := []LivePosition{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.employee_id, e.name, COALESCE(d.name,''), r.check_in_at,
				EXISTS (SELECT 1 FROM attendance_breaks b WHERE b.company_id=r.company_id AND b.employee_id=r.employee_id AND b.ended_at IS NULL),
				p.latitude, p.longitude, p.accuracy_m, p.captured_at,
				EXISTS (SELECT 1 FROM tracking_sessions ts WHERE ts.company_id=r.company_id AND ts.employee_id=r.employee_id AND ts.status='active'),
				(SELECT ts.id FROM tracking_sessions ts WHERE ts.company_id=r.company_id AND ts.employee_id=r.employee_id AND ts.status='active' LIMIT 1)
			FROM attendance_records r
			JOIN employees e ON e.id=r.employee_id
			LEFT JOIN departments d ON d.id=e.department_id
			LEFT JOIN LATERAL (
				SELECT latitude, longitude, accuracy_m, captured_at FROM (
					SELECT lp.latitude, lp.longitude, lp.accuracy_m, lp.captured_at FROM location_pings lp
					WHERE lp.company_id=r.company_id AND lp.employee_id=r.employee_id AND lp.captured_at >= r.check_in_at
					UNION ALL
					SELECT tp.latitude, tp.longitude, tp.accuracy_m, tp.recorded_at FROM tracking_points tp
					WHERE tp.company_id=r.company_id AND tp.employee_id=r.employee_id AND tp.recorded_at >= r.check_in_at
				) u ORDER BY captured_at DESC LIMIT 1) p ON true
			WHERE r.company_id=$1 AND `+openRecordSQL+`
			ORDER BY e.name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p LivePosition
			if err := rows.Scan(&p.EmployeeID, &p.Name, &p.Department, &p.CheckInAt, &p.OnBreak, &p.Latitude, &p.Longitude, &p.AccuracyM, &p.CapturedAt, &p.TrackingActive, &p.TrackingSession); err != nil {
				return err
			}
			classify(&p, locs, clock.Now())
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

// classify mengisi lokasi terdekat, jarak, dan status posisi.
func classify(p *LivePosition, locs []org.Location, now time.Time) {
	if p.CapturedAt == nil || p.Latitude == nil || p.Longitude == nil {
		p.Status = "no_signal"
		return
	}
	best := -1
	var bestDist float64
	for i, l := range locs {
		if d := haversineM(*p.Latitude, *p.Longitude, l.Latitude, l.Longitude); best < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	switch {
	case best < 0:
		p.Status = "active"
	case bestDist <= float64(locs[best].RadiusM):
		p.Status, p.LocationName, p.DistanceM = "on_site", locs[best].Name, &bestDist
	default:
		p.Status, p.LocationName, p.DistanceM = "off_site", locs[best].Name, &bestDist
	}
	if now.Sub(*p.CapturedAt) > staleAfter {
		p.Status = "stale"
	}
}
