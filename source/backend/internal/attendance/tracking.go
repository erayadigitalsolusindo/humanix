package attendance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

// TrackingSession: satu sesi perjalanan dinas/kunjungan lapangan milik karyawan.
type TrackingSession struct {
	ID           uuid.UUID  `json:"id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name,omitempty"`
	Department   string     `json:"department,omitempty"`
	StartAt      time.Time  `json:"start_at"`
	EndAt        *time.Time `json:"end_at,omitempty"`
	Status       string     `json:"status"`
	DistanceM    float64    `json:"distance_m"`
	PointCount   int        `json:"point_count"`
	VisitCount   int        `json:"visit_count"`
	LastAt       *time.Time `json:"last_at,omitempty"`
	LastLat      *float64   `json:"last_lat,omitempty"`
	LastLng      *float64   `json:"last_lng,omitempty"`
}

type TrackingPoint struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	AccuracyM  float64   `json:"accuracy_m"`
	SpeedMps   *float64  `json:"speed_mps,omitempty"`
	Heading    *float64  `json:"heading,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

type TrackingPointInput struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	AccuracyM  float64   `json:"accuracy_m"`
	SpeedMps   *float64  `json:"speed_mps"`
	Heading    *float64  `json:"heading"`
	IsMocked   bool      `json:"is_mocked"`
	RecordedAt time.Time `json:"recorded_at"`
}

type TrackingPointsInput struct {
	Points []TrackingPointInput `json:"points"`
}

type TrackingLiveItem struct {
	SessionID    uuid.UUID  `json:"session_id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name"`
	Department   string     `json:"department"`
	StartAt      time.Time  `json:"start_at"`
	DistanceM    float64    `json:"distance_m"`
	PointCount   int        `json:"point_count"`
	LastLat      *float64   `json:"last_lat"`
	LastLng      *float64   `json:"last_lng"`
	LastAt       *time.Time `json:"last_at"`
	Status       string     `json:"status"` // active | idle | stale | no_signal
	VisitID      *uuid.UUID `json:"visit_id,omitempty"`
	ClientName   string     `json:"client_name,omitempty"`
	VisitArrived *time.Time `json:"visit_arrived_at,omitempty"`
}

const visitCols = `id, employee_id, client_id, session_id, latitude, longitude, arrived_at, left_at, duration_min, COALESCE(notes,'')`

func scanVisit(row pgx.Row) (ClientVisit, error) {
	var v ClientVisit
	err := row.Scan(&v.ID, &v.EmployeeID, &v.ClientID, &v.SessionID, &v.Latitude, &v.Longitude, &v.ArrivedAt, &v.LeftAt, &v.DurationMin, &v.Notes)
	return v, err
}

type ClientVisit struct {
	ID           uuid.UUID  `json:"id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name,omitempty"`
	ClientID     *uuid.UUID `json:"client_id"`
	ClientName   string     `json:"client_name"`
	SessionID    *uuid.UUID `json:"session_id,omitempty"`
	Latitude     *float64   `json:"latitude"`
	Longitude    *float64   `json:"longitude"`
	ArrivedAt    time.Time  `json:"arrived_at"`
	LeftAt       *time.Time `json:"left_at,omitempty"`
	DurationMin  *int       `json:"duration_min,omitempty"`
	Notes        string     `json:"notes,omitempty"`
}

type VisitInput struct {
	// ID diisi aplikasi untuk kunjungan offline (idempoten); kosong = server membuat id baru.
	ID        *uuid.UUID `json:"id"`
	ClientID  *uuid.UUID `json:"client_id"`
	SessionID *uuid.UUID `json:"session_id"`
	Latitude  *float64   `json:"latitude"`
	Longitude *float64   `json:"longitude"`
	ArrivedAt *time.Time `json:"arrived_at"`
	Notes     string     `json:"notes"`
}

// VisitEndInput: left_at diisi aplikasi untuk kunjungan yang diakhiri saat offline.
type VisitEndInput struct {
	LeftAt *time.Time `json:"left_at"`
}

type SessionRoute struct {
	Session TrackingSession `json:"session"`
	Points  []TrackingPoint `json:"points"`
	Visits  []ClientVisit   `json:"visits"`
}

type TrackingReportRow struct {
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Sessions     int       `json:"sessions"`
	DurationMin  int       `json:"duration_min"`
	DistanceM    float64   `json:"distance_m"`
	Points       int       `json:"points"`
	Visits       int       `json:"visits"`
	VisitMinutes int       `json:"visit_minutes"`
}

type TrackingSettings struct {
	IncentivePerKm    int64 `json:"incentive_per_km"`
	IncentivePerVisit int64 `json:"incentive_per_visit"`
}

const trackingSessionCols = `s.id, s.employee_id, e.name, COALESCE(d.name,''), s.start_at, s.end_at, s.status, s.distance_m,
	(SELECT count(*) FROM tracking_points p WHERE p.session_id=s.id),
	(SELECT count(*) FROM client_visits v WHERE v.session_id=s.id),
	s.last_at, s.last_lat, s.last_lng`

func scanTrackingSession(row pgx.Row) (TrackingSession, error) {
	var s TrackingSession
	err := row.Scan(&s.ID, &s.EmployeeID, &s.EmployeeName, &s.Department, &s.StartAt, &s.EndAt, &s.Status, &s.DistanceM,
		&s.PointCount, &s.VisitCount, &s.LastAt, &s.LastLat, &s.LastLng)
	return s, err
}

// StartTrackingSession memulai sesi live tracking; hanya satu sesi aktif per karyawan.
func (s *Service) StartTrackingSession(ctx context.Context, companyID, accountID uuid.UUID) (TrackingSession, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return TrackingSession{}, err
	}
	device := strings.TrimSpace(auth.DeviceIDFrom(ctx))
	var out TrackingSession
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO tracking_sessions (company_id, employee_id, device_id) VALUES ($1,$2,NULLIF($3,'')) RETURNING id`,
			companyID, ref.ID, device).Scan(&id)
		if isUnique(err) {
			return ErrTrackingActive
		}
		if err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.tracking.start", "tracking_session", id.String(), map[string]any{}); err != nil {
			return err
		}
		out, err = scanTrackingSession(tx.QueryRow(ctx, `SELECT `+trackingSessionCols+`
			FROM tracking_sessions s JOIN employees e ON e.id=s.employee_id LEFT JOIN departments d ON d.id=e.department_id
			WHERE s.company_id=$1 AND s.id=$2`, companyID, id))
		return err
	})
	return out, err
}

// EndTrackingSession mengakhiri sesi milik karyawan dan menutup kunjungan yang masih terbuka.
func (s *Service) EndTrackingSession(ctx context.Context, companyID, accountID, sessionID uuid.UUID) (TrackingSession, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return TrackingSession{}, err
	}
	var out TrackingSession
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var empID uuid.UUID
		var status string
		err := tx.QueryRow(ctx, `SELECT employee_id, status FROM tracking_sessions WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, sessionID).Scan(&empID, &status)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && empID != ref.ID) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `UPDATE tracking_sessions SET status='ended', end_at=now() WHERE company_id=$1 AND id=$2`, companyID, sessionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE client_visits SET left_at=now(),
			duration_min=GREATEST(0, ROUND(EXTRACT(EPOCH FROM (now()-arrived_at))/60))::int
			WHERE company_id=$1 AND session_id=$2 AND left_at IS NULL`, companyID, sessionID); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.tracking.end", "tracking_session", sessionID.String(), map[string]any{}); err != nil {
			return err
		}
		out, err = scanTrackingSession(tx.QueryRow(ctx, `SELECT `+trackingSessionCols+`
			FROM tracking_sessions s JOIN employees e ON e.id=s.employee_id LEFT JOIN departments d ON d.id=e.department_id
			WHERE s.company_id=$1 AND s.id=$2`, companyID, sessionID))
		return err
	})
	return out, err
}

// ActiveTrackingSession mengembalikan sesi aktif milik karyawan, atau nil bila tidak ada.
func (s *Service) ActiveTrackingSession(ctx context.Context, companyID, accountID uuid.UUID) (*TrackingSession, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	var out *TrackingSession
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		sess, err := scanTrackingSession(tx.QueryRow(ctx, `SELECT `+trackingSessionCols+`
			FROM tracking_sessions s JOIN employees e ON e.id=s.employee_id LEFT JOIN departments d ON d.id=e.department_id
			WHERE s.company_id=$1 AND s.employee_id=$2 AND s.status='active'`, companyID, ref.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out = &sess
		return nil
	})
	return out, err
}

// AddTrackingPoints menyimpan batch titik secara idempoten (session_id, recorded_at),
// menolak lokasi palsu, lalu menghitung ulang jarak tempuh sesi (haversine).
func (s *Service) AddTrackingPoints(ctx context.Context, companyID, accountID, sessionID uuid.UUID, in TrackingPointsInput) (int, float64, error) {
	if len(in.Points) == 0 || len(in.Points) > 500 {
		return 0, 0, &InputError{Fields: map[string]string{"points": "isi 1–500 titik"}}
	}
	now := clock.Now()
	e := validate.Errors{}
	for i, p := range in.Points {
		key := "points[" + itoa(i) + "]"
		if p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180 {
			e.Add(key, "koordinat tidak valid")
		}
		if p.AccuracyM < 0 {
			e.Add(key, "accuracy_m tidak boleh negatif")
		}
		if !p.RecordedAt.IsZero() && p.RecordedAt.After(now.Add(5*time.Minute)) {
			e.Add(key, "recorded_at tidak boleh di masa depan")
		}
	}
	if !e.OK() {
		return 0, 0, &InputError{Fields: e}
	}
	for _, p := range in.Points {
		if p.IsMocked {
			return 0, 0, ErrMockLocation
		}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return 0, 0, err
	}
	var inserted int
	var distance float64
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		var empID uuid.UUID
		var status string
		var endAt *time.Time
		err := tx.QueryRow(ctx, `SELECT employee_id, status, end_at FROM tracking_sessions WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, sessionID).Scan(&empID, &status, &endAt)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && empID != ref.ID) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		for _, p := range in.Points {
			at := p.RecordedAt
			if at.IsZero() {
				at = now
			}
			if status == "ended" {
				if endAt == nil || at.After(endAt.Add(5*time.Minute)) {
					return ErrInvalidState
				}
			}
			tag, err := tx.Exec(ctx, `INSERT INTO tracking_points (company_id, session_id, employee_id, latitude, longitude, accuracy_m, speed_mps, heading, is_mock, recorded_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,false,$9) ON CONFLICT (session_id, recorded_at) DO NOTHING`,
				companyID, sessionID, ref.ID, p.Latitude, p.Longitude, p.AccuracyM, p.SpeedMps, p.Heading, at.UTC())
			if err != nil {
				return err
			}
			inserted += int(tag.RowsAffected())
		}
		rows, err := tx.Query(ctx, `SELECT latitude, longitude FROM tracking_points WHERE company_id=$1 AND session_id=$2 ORDER BY recorded_at`, companyID, sessionID)
		if err != nil {
			return err
		}
		var prevLat, prevLng float64
		havePrev := false
		var lastLat, lastLng float64
		var lastAt time.Time
		for rows.Next() {
			var lat, lng float64
			if err := rows.Scan(&lat, &lng); err != nil {
				rows.Close()
				return err
			}
			if havePrev {
				distance += haversineM(prevLat, prevLng, lat, lng)
			}
			prevLat, prevLng, havePrev = lat, lng, true
			lastLat, lastLng = lat, lng
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if havePrev {
			if err := tx.QueryRow(ctx, `SELECT recorded_at FROM tracking_points WHERE company_id=$1 AND session_id=$2 ORDER BY recorded_at DESC LIMIT 1`, companyID, sessionID).Scan(&lastAt); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE tracking_sessions SET distance_m=$3, last_lat=$4, last_lng=$5, last_at=$6 WHERE company_id=$1 AND id=$2`,
				companyID, sessionID, distance, lastLat, lastLng, lastAt); err != nil {
				return err
			}
		}
		return nil
	})
	return inserted, distance, err
}

// PurgeTrackingPoints menghapus titik rute berumur lebih dari 90 hari. Dijalankan worker sekali sehari, bukan
// di setiap kiriman titik: saringannya memindai semua titik perusahaan.
func (s *Service) PurgeTrackingPoints(ctx context.Context, companyID uuid.UUID) (int64, error) {
	var n int64
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM tracking_points WHERE company_id=$1 AND recorded_at < now() - interval '90 days'`, companyID)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// LiveTracking: sesi aktif beserta posisi terakhir, status aktivitas, dan kunjungan berjalan.
func (s *Service) LiveTracking(ctx context.Context, companyID uuid.UUID) ([]TrackingLiveItem, error) {
	out := []TrackingLiveItem{}
	now := clock.Now()
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT s.id, s.employee_id, e.name, COALESCE(d.name,''), s.start_at, s.distance_m,
				(SELECT count(*) FROM tracking_points p WHERE p.session_id=s.id),
				s.last_lat, s.last_lng, s.last_at, v.id, COALESCE(c.name,''), v.arrived_at, p10.latitude, p10.longitude
			FROM tracking_sessions s
			JOIN employees e ON e.id=s.employee_id
			LEFT JOIN departments d ON d.id=e.department_id
			LEFT JOIN LATERAL (SELECT cv.id, cv.client_id, cv.arrived_at FROM client_visits cv
				WHERE cv.company_id=s.company_id AND cv.session_id=s.id AND cv.left_at IS NULL
				ORDER BY cv.arrived_at DESC LIMIT 1) v ON true
			LEFT JOIN clients c ON c.id=v.client_id
			LEFT JOIN LATERAL (SELECT p.latitude, p.longitude FROM tracking_points p
				WHERE p.session_id=s.id AND p.recorded_at <= s.last_at - interval '10 minutes'
				ORDER BY p.recorded_at DESC LIMIT 1) p10 ON true
			WHERE s.company_id=$1 AND s.status='active' ORDER BY e.name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it TrackingLiveItem
			var oldLat, oldLng *float64
			if err := rows.Scan(&it.SessionID, &it.EmployeeID, &it.EmployeeName, &it.Department, &it.StartAt, &it.DistanceM,
				&it.PointCount, &it.LastLat, &it.LastLng, &it.LastAt, &it.VisitID, &it.ClientName, &it.VisitArrived, &oldLat, &oldLng); err != nil {
				return err
			}
			switch {
			case it.LastAt == nil || it.LastLat == nil || it.LastLng == nil:
				it.Status = "no_signal"
			case now.Sub(*it.LastAt) > staleAfter:
				it.Status = "stale"
			case oldLat != nil && oldLng != nil && haversineM(*it.LastLat, *it.LastLng, *oldLat, *oldLng) < 50:
				it.Status = "idle"
			default:
				it.Status = "active"
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	return out, err
}

func trackingRange(from, to string) (string, string, error) {
	now := clock.Now().In(clock.Jakarta())
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	e := validate.Errors{}
	if from == "" && to == "" {
		to = now.Format("2006-01-02")
		from = now.AddDate(0, 0, -6).Format("2006-01-02")
	}
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			e.Add("from", "format YYYY-MM-DD")
		}
	}
	if to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			e.Add("to", "format YYYY-MM-DD")
		}
	} else {
		to = now.Format("2006-01-02")
	}
	if from == "" {
		from = to
	}
	if from > to {
		e.Add("to", "tidak boleh sebelum from")
	}
	if !e.OK() {
		return "", "", &InputError{Fields: e}
	}
	return from, to, nil
}

// ListTrackingSessions: daftar sesi pada rentang tanggal (WIB), opsional per karyawan.
func (s *Service) ListTrackingSessions(ctx context.Context, companyID uuid.UUID, from, to string, employeeID *uuid.UUID) ([]TrackingSession, error) {
	from, to, err := trackingRange(from, to)
	if err != nil {
		return nil, err
	}
	out := []TrackingSession{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+trackingSessionCols+`
			FROM tracking_sessions s JOIN employees e ON e.id=s.employee_id LEFT JOIN departments d ON d.id=e.department_id
			WHERE s.company_id=$1 AND (s.start_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
			  AND ($4::uuid IS NULL OR s.employee_id=$4)
			ORDER BY s.start_at DESC LIMIT 300`, companyID, from, to, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanTrackingSession(rows)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

// MyVisits: kunjungan milik karyawan yang login, opsional dibatasi ke satu sesi miliknya.
func (s *Service) MyVisits(ctx context.Context, companyID, accountID uuid.UUID, sessionID *uuid.UUID) ([]ClientVisit, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []ClientVisit{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT v.id, v.employee_id, e.name, v.client_id, COALESCE(c.name,''), v.session_id, v.latitude, v.longitude,
				v.arrived_at, v.left_at, v.duration_min, COALESCE(v.notes,'')
			FROM client_visits v JOIN employees e ON e.id=v.employee_id LEFT JOIN clients c ON c.id=v.client_id
			WHERE v.company_id=$1 AND v.employee_id=$2 AND ($3::uuid IS NULL OR v.session_id=$3)
			ORDER BY v.arrived_at DESC LIMIT 200`, companyID, ref.ID, sessionID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v ClientVisit
			if err := rows.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.ClientID, &v.ClientName, &v.SessionID, &v.Latitude, &v.Longitude,
				&v.ArrivedAt, &v.LeftAt, &v.DurationMin, &v.Notes); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// TrackingRoute: rute lengkap satu sesi (titik + kunjungan).
func (s *Service) TrackingRoute(ctx context.Context, companyID, sessionID uuid.UUID) (SessionRoute, error) {
	var out SessionRoute
	out.Points, out.Visits = []TrackingPoint{}, []ClientVisit{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		sess, err := scanTrackingSession(tx.QueryRow(ctx, `SELECT `+trackingSessionCols+`
			FROM tracking_sessions s JOIN employees e ON e.id=s.employee_id LEFT JOIN departments d ON d.id=e.department_id
			WHERE s.company_id=$1 AND s.id=$2`, companyID, sessionID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out.Session = sess
		prows, err := tx.Query(ctx, `SELECT latitude, longitude, accuracy_m, speed_mps, heading, recorded_at
			FROM tracking_points WHERE company_id=$1 AND session_id=$2 ORDER BY recorded_at LIMIT 5000`, companyID, sessionID)
		if err != nil {
			return err
		}
		for prows.Next() {
			var p TrackingPoint
			if err := prows.Scan(&p.Latitude, &p.Longitude, &p.AccuracyM, &p.SpeedMps, &p.Heading, &p.RecordedAt); err != nil {
				prows.Close()
				return err
			}
			out.Points = append(out.Points, p)
		}
		prows.Close()
		if err := prows.Err(); err != nil {
			return err
		}
		vrows, err := tx.Query(ctx, `SELECT v.id, v.employee_id, e.name, v.client_id, COALESCE(c.name,''), v.session_id, v.latitude, v.longitude,
				v.arrived_at, v.left_at, v.duration_min, COALESCE(v.notes,'')
			FROM client_visits v JOIN employees e ON e.id=v.employee_id LEFT JOIN clients c ON c.id=v.client_id
			WHERE v.company_id=$1 AND v.session_id=$2 ORDER BY v.arrived_at`, companyID, sessionID)
		if err != nil {
			return err
		}
		for vrows.Next() {
			var v ClientVisit
			if err := vrows.Scan(&v.ID, &v.EmployeeID, &v.EmployeeName, &v.ClientID, &v.ClientName, &v.SessionID, &v.Latitude, &v.Longitude,
				&v.ArrivedAt, &v.LeftAt, &v.DurationMin, &v.Notes); err != nil {
				vrows.Close()
				return err
			}
			out.Visits = append(out.Visits, v)
		}
		vrows.Close()
		return vrows.Err()
	})
	return out, err
}

// TrackingReport: rekap jarak tempuh, kunjungan, dan durasi per karyawan pada periode (WIB).
func (s *Service) TrackingReport(ctx context.Context, companyID uuid.UUID, from, to string, employeeID *uuid.UUID) (string, string, []TrackingReportRow, error) {
	from, to, err := trackingRange(from, to)
	if err != nil {
		return "", "", nil, err
	}
	out := []TrackingReportRow{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.id, e.name,
				COALESCE(ss.sessions,0), COALESCE(ss.duration_min,0), COALESCE(ss.distance_m,0), COALESCE(ss.points,0),
				COALESCE(vv.visits,0), COALESCE(vv.visit_minutes,0)
			FROM employees e
			LEFT JOIN (
				SELECT ts.employee_id, count(*) AS sessions,
					COALESCE(SUM(GREATEST(0, EXTRACT(EPOCH FROM (COALESCE(ts.end_at, now())-ts.start_at))/60))::int,0) AS duration_min,
					COALESCE(SUM(ts.distance_m),0) AS distance_m,
					(SELECT count(*) FROM tracking_points p JOIN tracking_sessions t2 ON t2.id=p.session_id
						WHERE t2.company_id=$1 AND t2.employee_id=ts.employee_id
						  AND (t2.start_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date) AS points
				FROM tracking_sessions ts
				WHERE ts.company_id=$1 AND (ts.start_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				GROUP BY ts.employee_id
			) ss ON ss.employee_id=e.id
			LEFT JOIN (
				SELECT cv.employee_id, count(*) AS visits,
					COALESCE(SUM(COALESCE(cv.duration_min, GREATEST(0, ROUND(EXTRACT(EPOCH FROM (COALESCE(cv.left_at, now())-cv.arrived_at))/60))::int)),0) AS visit_minutes
				FROM client_visits cv
				WHERE cv.company_id=$1 AND (cv.arrived_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				GROUP BY cv.employee_id
			) vv ON vv.employee_id=e.id
			WHERE e.company_id=$1 AND ($4::uuid IS NULL OR e.id=$4) AND (ss.sessions IS NOT NULL OR vv.visits IS NOT NULL)
			ORDER BY e.name`, companyID, from, to, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r TrackingReportRow
			if err := rows.Scan(&r.EmployeeID, &r.EmployeeName, &r.Sessions, &r.DurationMin, &r.DistanceM, &r.Points, &r.Visits, &r.VisitMinutes); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return from, to, out, err
}

// StartVisit mencatat kunjungan klien pada sesi aktif; satu kunjungan terbuka per karyawan.
// Bila ID dari aplikasi sudah ada milik karyawan yang sama, kunjungan itu dikembalikan (idempoten untuk antrian offline).
func (s *Service) StartVisit(ctx context.Context, companyID, accountID uuid.UUID, in VisitInput) (ClientVisit, error) {
	in.Notes = strings.TrimSpace(in.Notes)
	e := validate.Errors{}
	if in.ClientID == nil || *in.ClientID == uuid.Nil {
		e.Add("client_id", "wajib diisi")
	}
	if in.ID != nil && *in.ID == uuid.Nil {
		e.Add("id", "tidak valid")
	}
	if in.Latitude != nil && (*in.Latitude < -90 || *in.Latitude > 90) {
		e.Add("latitude", "harus antara -90 dan 90")
	}
	if in.Longitude != nil && (*in.Longitude < -180 || *in.Longitude > 180) {
		e.Add("longitude", "harus antara -180 dan 180")
	}
	if in.ArrivedAt != nil {
		now := clock.Now()
		if in.ArrivedAt.After(now.Add(2 * time.Minute)) {
			e.Add("arrived_at", "waktu rekam tidak boleh di masa depan")
		} else if in.ArrivedAt.Before(now.Add(-maxOfflineAge)) {
			e.Add("arrived_at", "kunjungan offline lebih dari 24 jam")
		}
	}
	validate.MaxLen(e, "notes", in.Notes, 500)
	if !e.OK() {
		return ClientVisit{}, &InputError{Fields: e}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return ClientVisit{}, err
	}
	var out ClientVisit
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		if in.ID != nil {
			v, err := scanVisit(tx.QueryRow(ctx, `SELECT `+visitCols+` FROM client_visits WHERE company_id=$1 AND id=$2 AND employee_id=$3`, companyID, *in.ID, ref.ID))
			if err == nil {
				v.EmployeeName = ref.Name
				if v.ClientID != nil {
					_ = tx.QueryRow(ctx, `SELECT name FROM clients WHERE company_id=$1 AND id=$2`, companyID, *v.ClientID).Scan(&v.ClientName)
				}
				out = v
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var clientName string
		err := tx.QueryRow(ctx, `SELECT name FROM clients WHERE company_id=$1 AND id=$2`, companyID, *in.ClientID).Scan(&clientName)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		sessionID := in.SessionID
		if sessionID == nil {
			var active uuid.UUID
			err := tx.QueryRow(ctx, `SELECT id FROM tracking_sessions WHERE company_id=$1 AND employee_id=$2 AND status='active'`, companyID, ref.ID).Scan(&active)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoTrackingSession
			}
			if err != nil {
				return err
			}
			sessionID = &active
		} else {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tracking_sessions WHERE company_id=$1 AND id=$2 AND employee_id=$3 AND status='active')`,
				companyID, *sessionID, ref.ID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNoTrackingSession
			}
		}
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM client_visits WHERE company_id=$1 AND employee_id=$2 AND left_at IS NULL)`, companyID, ref.ID).Scan(&open); err != nil {
			return err
		}
		if open {
			return ErrVisitOpen
		}
		var arrivedAt *time.Time
		if in.ArrivedAt != nil {
			at := in.ArrivedAt.UTC()
			arrivedAt = &at
		}
		err = tx.QueryRow(ctx, `INSERT INTO client_visits (id, company_id, employee_id, client_id, session_id, latitude, longitude, arrived_at, notes)
			VALUES (COALESCE($8, gen_random_uuid()),$1,$2,$3,$4,$5,$6,COALESCE($9, now()),NULLIF($7,''))
			RETURNING id, arrived_at`, companyID, ref.ID, *in.ClientID, *sessionID, in.Latitude, in.Longitude, in.Notes, in.ID, arrivedAt).Scan(&out.ID, &out.ArrivedAt)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out.EmployeeID, out.EmployeeName, out.ClientID, out.ClientName = ref.ID, ref.Name, in.ClientID, clientName
		out.SessionID, out.Latitude, out.Longitude, out.Notes = sessionID, in.Latitude, in.Longitude, in.Notes
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.visit.start", "client_visit", out.ID.String(), map[string]any{"client_id": *in.ClientID})
	})
	return out, err
}

// EndVisit menutup kunjungan klien dan menghitung durasinya (menit).
func (s *Service) EndVisit(ctx context.Context, companyID, accountID uuid.UUID, visitID uuid.UUID, in VisitEndInput) (ClientVisit, error) {
	e := validate.Errors{}
	if in.LeftAt != nil {
		now := clock.Now()
		if in.LeftAt.After(now.Add(2 * time.Minute)) {
			e.Add("left_at", "waktu rekam tidak boleh di masa depan")
		} else if in.LeftAt.Before(now.Add(-maxOfflineAge)) {
			e.Add("left_at", "kunjungan offline lebih dari 24 jam")
		}
	}
	if !e.OK() {
		return ClientVisit{}, &InputError{Fields: e}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return ClientVisit{}, err
	}
	leftAt := clock.Now()
	if in.LeftAt != nil {
		leftAt = in.LeftAt.UTC()
	}
	var out ClientVisit
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		v, err := scanVisit(tx.QueryRow(ctx, `UPDATE client_visits SET left_at=$4,
				duration_min=GREATEST(0, ROUND(EXTRACT(EPOCH FROM ($4::timestamptz-arrived_at))/60))::int
			WHERE company_id=$1 AND id=$2 AND employee_id=$3 AND left_at IS NULL
			RETURNING `+visitCols, companyID, visitID, ref.ID, leftAt))
		alreadyClosed := errors.Is(err, pgx.ErrNoRows)
		if alreadyClosed {
			v, err = scanVisit(tx.QueryRow(ctx, `SELECT `+visitCols+` FROM client_visits WHERE company_id=$1 AND id=$2 AND employee_id=$3`, companyID, visitID, ref.ID))
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		out = v
		out.EmployeeName = ref.Name
		if out.ClientID != nil {
			_ = tx.QueryRow(ctx, `SELECT name FROM clients WHERE company_id=$1 AND id=$2`, companyID, *out.ClientID).Scan(&out.ClientName)
		}
		if alreadyClosed {
			return nil
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.visit.end", "client_visit", out.ID.String(), map[string]any{})
	})
	return out, err
}

func (s *Service) GetTrackingSettings(ctx context.Context, companyID uuid.UUID) (TrackingSettings, error) {
	var st TrackingSettings
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT incentive_per_km, incentive_per_visit FROM tracking_settings WHERE company_id=$1`, companyID).
			Scan(&st.IncentivePerKm, &st.IncentivePerVisit)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return st, err
}

func (s *Service) SetTrackingSettings(ctx context.Context, companyID, accountID uuid.UUID, in TrackingSettings) (TrackingSettings, error) {
	e := validate.Errors{}
	if in.IncentivePerKm < 0 {
		e.Add("incentive_per_km", "tidak boleh negatif")
	}
	if in.IncentivePerVisit < 0 {
		e.Add("incentive_per_visit", "tidak boleh negatif")
	}
	if !e.OK() {
		return TrackingSettings{}, &InputError{Fields: e}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tracking_settings (company_id, incentive_per_km, incentive_per_visit)
			VALUES ($1,$2,$3)
			ON CONFLICT (company_id) DO UPDATE SET incentive_per_km=EXCLUDED.incentive_per_km,
				incentive_per_visit=EXCLUDED.incentive_per_visit, updated_at=now()`,
			companyID, in.IncentivePerKm, in.IncentivePerVisit); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.tracking.settings", "tracking_settings", companyID.String(),
			map[string]any{"incentive_per_km": in.IncentivePerKm, "incentive_per_visit": in.IncentivePerVisit})
	})
	return in, err
}
