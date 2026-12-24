package attendance

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct {
	pool *pgxpool.Pool
	org  *org.Service
	emp  *employee.Service
	// faceKey: kunci AES-256-GCM templat wajah (SECRET_KEY).
	faceKey []byte
}

func New(pool *pgxpool.Pool, orgSvc *org.Service, empSvc *employee.Service) *Service {
	return &Service{pool: pool, org: orgSvc, emp: empSvc}
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// haversineM mengembalikan jarak dua titik (meter).
func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// maxOfflineAge membatasi umur presensi offline agar jam perangkat tidak bisa dipakai memundurkan absen.
const maxOfflineAge = 24 * time.Hour

// punchTime: waktu rekam offline (bila ada) atau waktu server, plus nilai kolom source.
func punchTime(in PunchInput) (time.Time, string) {
	if in.CapturedAt != nil {
		return in.CapturedAt.UTC(), "mobile_offline"
	}
	return clock.Now(), "mobile"
}

func validatePunch(in PunchInput) validate.Errors {
	e := validate.Errors{}
	if in.CapturedAt != nil {
		now := clock.Now()
		if in.CapturedAt.After(now.Add(2 * time.Minute)) {
			e.Add("captured_at", "waktu rekam tidak boleh di masa depan")
		} else if in.CapturedAt.Before(now.Add(-maxOfflineAge)) {
			e.Add("captured_at", "presensi offline lebih dari 24 jam; ajukan koreksi presensi")
		}
	}
	if in.Latitude < -90 || in.Latitude > 90 {
		e.Add("latitude", "harus antara -90 dan 90")
	}
	if in.Longitude < -180 || in.Longitude > 180 {
		e.Add("longitude", "harus antara -180 dan 180")
	}
	selfie := strings.TrimSpace(in.Selfie)
	if selfie == "" {
		e.Add("selfie", "selfie wajib diisi")
	} else if !strings.HasPrefix(selfie, "data:image/") {
		e.Add("selfie", "selfie harus berupa data URL gambar")
	} else if len(selfie) > 500_000 {
		e.Add("selfie", "ukuran foto terlalu besar")
	}
	return e
}

// checkGeofence memilih lokasi aktif terdekat dan menolak bila di luar radius,
// kecuali anywhere (WFH): tetap dicatat jaraknya, tanpa lokasi.
func (s *Service) checkGeofence(ctx context.Context, companyID uuid.UUID, lat, lng float64, anywhere bool, clientIP string) (locID *uuid.UUID, locName string, distM *float64, err error) {
	locs, err := s.org.ActiveLocations(ctx, companyID)
	if err != nil {
		return nil, "", nil, err
	}
	if len(locs) == 0 {
		return nil, "", nil, nil // belum ada geofence: izinkan
	}
	best := -1
	var bestDist float64
	for i, l := range locs {
		d := haversineM(lat, lng, l.Latitude, l.Longitude)
		if best < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	l := locs[best]
	if bestDist > float64(l.RadiusM) {
		if anywhere {
			return nil, "", &bestDist, nil
		}
		return nil, l.Name, &bestDist, &GeofenceError{LocationName: l.Name, DistanceM: bestDist, RadiusM: l.RadiusM}
	}
	// HR-ATT-15: clientIP kosong (presensi offline yang dikirim belakangan) tidak dicek.
	if clientIP != "" && !org.IPAllowed(clientIP, l.AllowedIPs) {
		return nil, l.Name, &bestDist, &IPError{LocationName: l.Name}
	}
	id := l.ID
	return &id, l.Name, &bestDist, nil
}

func parseHHMM(s string) (int, int) {
	var h, m int
	_, _ = fmtSscanf(s, &h, &m)
	return h, m
}

func fmtSscanf(s string, h, m *int) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, err
	}
	*h, *m = t.Hour(), t.Minute()
	return 2, nil
}

func roundMin(d time.Duration) int { return int(math.Round(d.Minutes())) }

// workMinutes = (pulang - masuk - total istirahat) dalam menit, minimal 0.
func workMinutes(in, out time.Time, breaks time.Duration) int {
	return max(0, roundMin(out.Sub(in)-breaks))
}

// breakTotalTx menjumlah istirahat tertutup pada catatan kerja tanggal date (WIB).
func breakTotalTx(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, date string) (time.Duration, error) {
	var sec float64
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(EXTRACT(EPOCH FROM (ended_at - started_at))),0)::float8 FROM attendance_breaks
		WHERE company_id=$1 AND employee_id=$2 AND date=$3::date AND ended_at IS NOT NULL`, companyID, employeeID, date).Scan(&sec)
	return time.Duration(sec * float64(time.Second)), err
}

func (s *Service) shiftInfo(ctx context.Context, companyID uuid.UUID, shiftID *uuid.UUID) (*org.Shift, error) {
	if shiftID == nil {
		return nil, nil
	}
	sh, err := s.org.ShiftByID(ctx, companyID, *shiftID)
	if errors.Is(err, org.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

// lateInfo menghitung keterlambatan relatif terhadap jadwal shift pada tanggal catatan presensi.
func lateInfo(sh *org.Shift, recordDate string, checkIn time.Time) (int, string) {
	if sh == nil {
		return 0, "on_time"
	}
	jak := clock.Jakarta()
	d, err := time.ParseInLocation("2006-01-02", recordDate, jak)
	if err != nil {
		return 0, "on_time"
	}
	h, m := parseHHMM(sh.StartTime)
	scheduled := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, jak)
	late := roundMin(checkIn.In(jak).Sub(scheduled))
	if late < 0 {
		late = 0
	}
	late -= sh.LateToleranceMinutes
	if late < 0 {
		late = 0
	}
	if late > 0 {
		return late, "late"
	}
	return 0, "on_time"
}

// shiftInfoTx membaca shift di dalam transaksi yang sedang berjalan.
func shiftInfoTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, shiftID *uuid.UUID) (*org.Shift, error) {
	if shiftID == nil {
		return nil, nil
	}
	var sh org.Shift
	err := tx.QueryRow(ctx, `SELECT id, name, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'), break_minutes, late_tolerance_minutes, crosses_midnight, work_days, is_active, created_at FROM shifts WHERE company_id = $1 AND id = $2`, companyID, *shiftID).
		Scan(&sh.ID, &sh.Name, &sh.StartTime, &sh.EndTime, &sh.BreakMinutes, &sh.LateToleranceMinutes, &sh.CrossesMidnight, &sh.WorkDays, &sh.IsActive, &sh.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

// CheckIn mencatat presensi masuk: validasi geofence, selfie, shift, dan keterlambatan.
func (s *Service) CheckIn(ctx context.Context, companyID, accountID uuid.UUID, in PunchInput) (Record, error) {
	if e := validatePunch(in); !e.OK() {
		return Record{}, &InputError{Fields: e}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Record{}, err
	}
	face, err := s.verifyPunch(ctx, companyID, ref.ID, in)
	if err != nil {
		return Record{}, err
	}
	now, source := punchTime(in)
	local := now.In(clock.Jakarta())
	date := local.Format("2006-01-02")
	sh, err := s.shiftInfo(ctx, companyID, ref.ShiftID)
	if err != nil {
		return Record{}, err
	}
	anywhere, err := s.canWorkAnywhere(ctx, companyID, ref, date, date)
	if err != nil {
		return Record{}, err
	}
	locID, _, dist, err := s.checkGeofence(ctx, companyID, in.Latitude, in.Longitude, anywhere, punchIP(in))
	if err != nil {
		return Record{}, err
	}
	late, status := lateInfo(sh, date, now)
	var rec Record
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		id := uuid.New()
		_, err := tx.Exec(ctx, `INSERT INTO attendance_records (id, company_id, employee_id, date, shift_id, check_in_at, check_in_lat, check_in_lng, check_in_accuracy_m, check_in_selfie, check_in_location_id, check_in_distance_m, check_in_status, late_minutes, source, note, check_in_face_score)
			VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$16,NULLIF($15,''),$17)`,
			id, companyID, ref.ID, date, ref.ShiftID, now, in.Latitude, in.Longitude, in.AccuracyM, in.Selfie, locID, dist, status, late, strings.TrimSpace(in.Note), source, face)
		if isUnique(err) {
			return ErrAlreadyCheckedIn
		}
		if err != nil {
			return err
		}
		rec, err = getRecordTx(ctx, tx, companyID, ref.ID, date)
		return err
	})
	return rec, err
}

// CheckOut mencatat presensi pulang dan menghitung durasi kerja / pulang cepat.
func (s *Service) CheckOut(ctx context.Context, companyID, accountID uuid.UUID, in PunchInput) (Record, error) {
	if e := validatePunch(in); !e.OK() {
		return Record{}, &InputError{Fields: e}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Record{}, err
	}
	face, err := s.verifyPunch(ctx, companyID, ref.ID, in)
	if err != nil {
		return Record{}, err
	}
	now, source := punchTime(in)
	jak := clock.Jakarta()
	local := now.In(jak)
	date := local.Format("2006-01-02")
	sh, err := s.shiftInfo(ctx, companyID, ref.ShiftID)
	if err != nil {
		return Record{}, err
	}
	// Shift malam yang mulai di hari terakhir izin WFH/WFA pulang setelah tanggalnya berganti.
	since := date
	if sh != nil && sh.CrossesMidnight {
		since = local.AddDate(0, 0, -1).Format("2006-01-02")
	}
	anywhere, err := s.canWorkAnywhere(ctx, companyID, ref, since, date)
	if err != nil {
		return Record{}, err
	}
	locID, _, dist, err := s.checkGeofence(ctx, companyID, in.Latitude, in.Longitude, anywhere, punchIP(in))
	if err != nil {
		return Record{}, err
	}
	var rec Record
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		// Shift lewat tengah malam: presensi pulang setelah 00:00 memakai catatan hari sebelumnya.
		targetDate := date
		var checkIn *time.Time
		var existingOut *time.Time
		scanErr := tx.QueryRow(ctx, `SELECT check_in_at, check_out_at FROM attendance_records WHERE company_id=$1 AND employee_id=$2 AND date=$3::date FOR UPDATE`, companyID, ref.ID, date).Scan(&checkIn, &existingOut)
		if (errors.Is(scanErr, pgx.ErrNoRows) || (scanErr == nil && checkIn == nil)) && sh != nil && sh.CrossesMidnight {
			prev := local.AddDate(0, 0, -1).Format("2006-01-02")
			var prevIn, prevOut *time.Time
			e2 := tx.QueryRow(ctx, `SELECT check_in_at, check_out_at FROM attendance_records WHERE company_id=$1 AND employee_id=$2 AND date=$3::date FOR UPDATE`, companyID, ref.ID, prev).Scan(&prevIn, &prevOut)
			if e2 == nil && prevIn != nil {
				targetDate, checkIn, existingOut, scanErr = prev, prevIn, prevOut, nil
			}
		}
		if errors.Is(scanErr, pgx.ErrNoRows) || (scanErr == nil && checkIn == nil) {
			return ErrNotCheckedIn
		}
		if scanErr != nil {
			return scanErr
		}
		if existingOut != nil {
			return ErrAlreadyCheckedOut
		}
		status := "on_time"
		early := 0
		if sh != nil {
			h, m := parseHHMM(sh.EndTime)
			baseDay, _ := time.ParseInLocation("2006-01-02", targetDate, jak)
			endDay := baseDay
			if sh.CrossesMidnight {
				endDay = baseDay.AddDate(0, 0, 1)
			}
			scheduled := time.Date(endDay.Year(), endDay.Month(), endDay.Day(), h, m, 0, 0, jak)
			early = roundMin(scheduled.Sub(local))
			if early < 0 {
				early = 0
			}
			if early > 0 {
				status = "early_leave"
			}
		}
		// Pulang menutup istirahat yang masih terbuka, lalu total istirahat tertutup mengurangi durasi kerja.
		if _, err := tx.Exec(ctx, `UPDATE attendance_breaks SET ended_at=GREATEST($1, started_at) WHERE company_id=$2 AND employee_id=$3 AND ended_at IS NULL`, now, companyID, ref.ID); err != nil {
			return err
		}
		brk, err := breakTotalTx(ctx, tx, companyID, ref.ID, targetDate)
		if err != nil {
			return err
		}
		if sh != nil {
			// Istirahat terjadwal shift minimal dipotong walau tidak dicatat; istirahat tercatat yang lebih lama menang.
			brk = max(brk, time.Duration(sh.BreakMinutes)*time.Minute)
		}
		work := workMinutes(*checkIn, now, brk)
		_, err = tx.Exec(ctx, `UPDATE attendance_records SET check_out_at=$1, check_out_lat=$2, check_out_lng=$3, check_out_accuracy_m=$4, check_out_selfie=$5, check_out_location_id=$6, check_out_distance_m=$7, check_out_status=$8, early_leave_minutes=$9, work_minutes=$10, updated_at=now(), check_out_face_score=$15,
				source=CASE WHEN $14 = 'mobile_offline' THEN $14 ELSE source END
			WHERE company_id=$11 AND employee_id=$12 AND date=$13::date`,
			now, in.Latitude, in.Longitude, in.AccuracyM, in.Selfie, locID, dist, status, early, work, companyID, ref.ID, targetDate, source, face)
		if err != nil {
			return err
		}
		rec, err = getRecordTx(ctx, tx, companyID, ref.ID, targetDate)
		return err
	})
	return rec, err
}

const recordCols = `r.id, r.employee_id, e.name, COALESCE(d.name,''), to_char(r.date,'YYYY-MM-DD'), r.shift_id, COALESCE(sh.name,''),
	r.check_in_at, r.check_in_lat, r.check_in_lng, r.check_in_status, r.late_minutes,
	r.check_out_at, r.check_out_status, r.early_leave_minutes, r.work_minutes, COALESCE(l.name,''), r.source, COALESCE(r.note,''),
	(r.check_in_location_id IS NULL AND r.check_in_distance_m IS NOT NULL), r.check_in_face_score::float8, r.check_out_face_score::float8, r.check_out_auto`

const recordFrom = `FROM attendance_records r
	JOIN employees e ON e.id = r.employee_id
	LEFT JOIN departments d ON d.id = e.department_id
	LEFT JOIN shifts sh ON sh.id = r.shift_id
	LEFT JOIN attendance_locations l ON l.id = COALESCE(r.check_out_location_id, r.check_in_location_id)`

func scanRecord(row pgx.Row) (Record, error) {
	var r Record
	err := row.Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.DepartmentName, &r.Date, &r.ShiftID, &r.ShiftName,
		&r.CheckInAt, &r.CheckInLat, &r.CheckInLng, &r.CheckInStatus, &r.LateMinutes,
		&r.CheckOutAt, &r.CheckOutStatus, &r.EarlyLeaveMinutes, &r.WorkMinutes, &r.LocationName, &r.Source, &r.Note, &r.WFH, &r.CheckInFaceScore, &r.CheckOutFaceScore, &r.CheckOutAuto)
	return r, err
}

func getRecordTx(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, date string) (Record, error) {
	r, err := scanRecord(tx.QueryRow(ctx, `SELECT `+recordCols+` `+recordFrom+` WHERE r.company_id=$1 AND r.employee_id=$2 AND r.date=$3::date`, companyID, employeeID, date))
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	return r, err
}

// Today mengembalikan jadwal, lokasi presensi, dan catatan hari ini untuk karyawan yang login.
func (s *Service) Today(ctx context.Context, companyID, accountID uuid.UUID) (TodayInfo, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return TodayInfo{}, err
	}
	info := TodayInfo{Date: clock.Now().In(clock.Jakarta()).Format("2006-01-02"), Locations: []Location{}, Breaks: []Break{}}
	if set, err := s.GetSettings(ctx, companyID); err == nil {
		info.FaceRequired = set.FaceRequired
	}
	if sh, err := s.shiftInfo(ctx, companyID, ref.ShiftID); err == nil && sh != nil {
		info.Shift = &ShiftInfo{ID: sh.ID, Name: sh.Name, StartTime: sh.StartTime, EndTime: sh.EndTime, WorkDays: sh.WorkDays}
	}
	locs, err := s.org.ActiveLocations(ctx, companyID)
	if err != nil {
		return info, err
	}
	for _, l := range locs {
		info.Locations = append(info.Locations, Location{ID: l.ID, Name: l.Name, Latitude: l.Latitude, Longitude: l.Longitude, RadiusM: l.RadiusM})
	}
	_ = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rec, err := getRecordTx(ctx, tx, companyID, ref.ID, info.Date)
		if err == nil {
			info.Record = &rec
			return nil
		}
		// Shift lewat tengah malam: tampilkan catatan hari sebelumnya yang belum pulang.
		if info.Shift != nil {
			sh, _ := s.shiftInfo(ctx, companyID, ref.ShiftID)
			if sh != nil && sh.CrossesMidnight {
				prev := clock.Now().In(clock.Jakarta()).AddDate(0, 0, -1).Format("2006-01-02")
				if prevRec, err := getRecordTx(ctx, tx, companyID, ref.ID, prev); err == nil && prevRec.CheckOutAt == nil {
					info.Record = &prevRec
				}
			}
		}
		return nil
	})
	since := info.Date
	if info.Record != nil && info.Record.CheckOutAt == nil {
		since = info.Record.Date // shift malam yang belum pulang: izin kemarin masih berlaku
	}
	if info.WorkAnywhere, err = s.canWorkAnywhere(ctx, companyID, ref, since, info.Date); err != nil {
		return info, err
	}
	if info.Record != nil {
		_ = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id, to_char(date,'YYYY-MM-DD'), reason, COALESCE(note,''), started_at, ended_at
				FROM attendance_breaks WHERE company_id=$1 AND employee_id=$2 AND date=$3::date ORDER BY started_at`, companyID, ref.ID, info.Record.Date)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var b Break
				if err := rows.Scan(&b.ID, &b.Date, &b.Reason, &b.Note, &b.StartedAt, &b.EndedAt); err != nil {
					return err
				}
				info.Breaks = append(info.Breaks, b)
			}
			return rows.Err()
		})
	}
	return info, nil
}

func validBreakReason(r string) bool {
	for _, v := range BreakReasons {
		if v == r {
			return true
		}
	}
	return false
}

// StartBreak memulai istirahat; hanya di antara presensi masuk dan pulang, satu yang terbuka per karyawan.
func (s *Service) StartBreak(ctx context.Context, companyID, accountID uuid.UUID, in BreakInput) (Break, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	if !validBreakReason(in.Reason) {
		e.Add("reason", "pilih ibadah, makan, pribadi, atau lainnya")
	}
	if len(in.Note) > 200 {
		e.Add("note", "maksimal 200 karakter")
	}
	if !e.OK() {
		return Break{}, &InputError{Fields: e}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Break{}, err
	}
	var b Break
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		// Catatan kerja yang masih terbuka (kemarin dihitung untuk shift lewat tengah malam).
		var date string
		err := tx.QueryRow(ctx, `SELECT to_char(date,'YYYY-MM-DD') FROM attendance_records
			WHERE company_id=$1 AND employee_id=$2 AND check_in_at IS NOT NULL AND check_out_at IS NULL AND date >= $3::date - 1
			ORDER BY date DESC LIMIT 1`, companyID, ref.ID, clock.Now().In(clock.Jakarta()).Format("2006-01-02")).Scan(&date)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotCheckedIn
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO attendance_breaks (company_id, employee_id, date, reason, note) VALUES ($1,$2,$3::date,$4,NULLIF($5,''))
			RETURNING id, to_char(date,'YYYY-MM-DD'), reason, COALESCE(note,''), started_at, ended_at`,
			companyID, ref.ID, date, in.Reason, in.Note).Scan(&b.ID, &b.Date, &b.Reason, &b.Note, &b.StartedAt, &b.EndedAt)
		if isUnique(err) {
			return ErrOnBreak
		}
		return err
	})
	return b, err
}

// EndBreak menutup istirahat yang sedang berjalan.
func (s *Service) EndBreak(ctx context.Context, companyID, accountID uuid.UUID) (Break, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Break{}, err
	}
	var b Break
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `UPDATE attendance_breaks SET ended_at=now() WHERE company_id=$1 AND employee_id=$2 AND ended_at IS NULL
			RETURNING id, to_char(date,'YYYY-MM-DD'), reason, COALESCE(note,''), started_at, ended_at`, companyID, ref.ID).
			Scan(&b.ID, &b.Date, &b.Reason, &b.Note, &b.StartedAt, &b.EndedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoBreak
		}
		return err
	})
	return b, err
}

// MyHistory mengembalikan riwayat presensi karyawan yang login: rentang from..to (YYYY-MM-DD, maks 92 hari),
// atau bulan YYYY-MM, atau kosong = 30 hari terakhir.
func (s *Service) MyHistory(ctx context.Context, companyID, accountID uuid.UUID, month, from, to string) ([]Record, error) {
	if from != "" || to != "" {
		f, errF := time.Parse("2006-01-02", from)
		t, errT := time.Parse("2006-01-02", to)
		switch {
		case errF != nil || errT != nil:
			return nil, &InputError{Fields: map[string]string{"from": "from dan to wajib format YYYY-MM-DD"}}
		case t.Before(f):
			return nil, &InputError{Fields: map[string]string{"to": "tidak boleh sebelum from"}}
		case t.Sub(f) > 92*24*time.Hour:
			return nil, &InputError{Fields: map[string]string{"to": "rentang maksimal 92 hari"}}
		}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []Record{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if from != "" {
			rows, err = tx.Query(ctx, `SELECT `+recordCols+` `+recordFrom+` WHERE r.company_id=$1 AND r.employee_id=$2 AND r.date BETWEEN $3::date AND $4::date ORDER BY r.date DESC`, companyID, ref.ID, from, to)
		} else if month != "" {
			rows, err = tx.Query(ctx, `SELECT `+recordCols+` `+recordFrom+` WHERE r.company_id=$1 AND r.employee_id=$2 AND to_char(r.date,'YYYY-MM')=$3 ORDER BY r.date DESC`, companyID, ref.ID, month)
		} else {
			rows, err = tx.Query(ctx, `SELECT `+recordCols+` `+recordFrom+` WHERE r.company_id=$1 AND r.employee_id=$2 AND r.date >= CURRENT_DATE - 30 ORDER BY r.date DESC`, companyID, ref.ID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRecord(rows)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type RecapFilter struct {
	From         string
	To           string
	EmployeeID   *uuid.UUID
	DepartmentID *uuid.UUID
	Limit        int
	Offset       int
}

// Recap daftar kehadiran untuk HR/atasan.
func (s *Service) Recap(ctx context.Context, companyID uuid.UUID, f RecapFilter) ([]Record, error) {
	if f.Limit < 1 || f.Limit > 500 {
		f.Limit = 200
	}
	out := []Record{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		where := `r.company_id=$1`
		args := []any{companyID}
		add := func(v any) string {
			args = append(args, v)
			return "$" + itoa(len(args))
		}
		if f.From != "" {
			where += " AND r.date >= " + add(f.From) + "::date"
		}
		if f.To != "" {
			where += " AND r.date <= " + add(f.To) + "::date"
		}
		if f.EmployeeID != nil {
			where += " AND r.employee_id = " + add(*f.EmployeeID)
		}
		if f.DepartmentID != nil {
			where += " AND e.department_id = " + add(*f.DepartmentID)
		}
		lim := add(f.Limit)
		off := add(max(f.Offset, 0))
		rows, err := tx.Query(ctx, `SELECT `+recordCols+` `+recordFrom+` WHERE `+where+` ORDER BY r.date DESC, e.name, r.id LIMIT `+lim+` OFFSET `+off, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRecord(rows)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// CreateCorrection membuat pengajuan koreksi presensi (status pending, menunggu approval).
func (s *Service) CreateCorrection(ctx context.Context, companyID, accountID uuid.UUID, in CorrectionInput) (Correction, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	e := validate.Errors{}
	validate.Required(e, "reason", in.Reason)
	validate.MaxLen(e, "reason", in.Reason, 500)
	if in.Date == "" {
		e.Add("date", "wajib diisi")
	} else if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		e.Add("date", "format YYYY-MM-DD")
	}
	if in.CheckInAt == nil && in.CheckOutAt == nil {
		e.Add("check_in_at", "isi minimal salah satu: jam masuk atau jam pulang")
	}
	if in.CheckInAt != nil && in.CheckOutAt != nil && in.CheckOutAt.Before(*in.CheckInAt) {
		e.Add("check_out_at", "tidak boleh sebelum jam masuk")
	}
	in.Attachment = strings.TrimSpace(in.Attachment)
	if in.Attachment != "" && !strings.HasPrefix(in.Attachment, "data:image/") {
		e.Add("attachment", "lampiran harus berupa data URL gambar")
	} else if len(in.Attachment) > 700_000 {
		e.Add("attachment", "ukuran lampiran terlalu besar (maks 700 KB)")
	}
	if !e.OK() {
		return Correction{}, &InputError{Fields: e}
	}
	var c Correction
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, in.EmployeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return employee.ErrNotFound
		}
		err := tx.QueryRow(ctx, `INSERT INTO attendance_corrections (company_id, employee_id, date, check_in_at, check_out_at, reason, requested_by, attachment)
			VALUES ($1,$2,$3::date,$4,$5,$6,$7,NULLIF($8,'')) RETURNING id, employee_id, to_char(date,'YYYY-MM-DD'), check_in_at, check_out_at, reason, status, COALESCE(review_note,''), attachment IS NOT NULL, created_at`,
			companyID, in.EmployeeID, in.Date, in.CheckInAt, in.CheckOutAt, in.Reason, accountID, in.Attachment).
			Scan(&c.ID, &c.EmployeeID, &c.Date, &c.CheckInAt, &c.CheckOutAt, &c.Reason, &c.Status, &c.ReviewNote, &c.HasAttach, &c.CreatedAt)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT name FROM employees WHERE id=$1`, in.EmployeeID).Scan(&c.EmployeeName); err != nil {
			return err
		}
		if err := approval.Start(ctx, tx, companyID, approval.TypeCorrection, c.ID, in.EmployeeID, "Koreksi presensi "+in.Date+": "+in.Reason); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.correction.create", "attendance_correction", c.ID.String(), map[string]any{"employee_id": in.EmployeeID, "date": in.Date})
	})
	return c, err
}

// ListCorrections: ownEmployee != nil membatasi ke koreksi satu karyawan (pemegang attendance:view tanpa approve).
func (s *Service) ListCorrections(ctx context.Context, companyID uuid.UUID, status string, ownEmployee *uuid.UUID) ([]Correction, error) {
	out := []Correction{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		where := `c.company_id=$1`
		args := []any{companyID}
		if status != "" {
			args = append(args, status)
			where += ` AND c.status=$` + itoa(len(args))
		}
		if ownEmployee != nil {
			args = append(args, *ownEmployee)
			where += ` AND c.employee_id=$` + itoa(len(args))
		}
		rows, err := tx.Query(ctx, `SELECT `+correctionCols+`
			FROM attendance_corrections c JOIN employees e ON e.id=c.employee_id WHERE `+where+` ORDER BY c.created_at DESC LIMIT 200`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCorrection(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// ReviewCorrection menyetujui atau menolak koreksi; bila disetujui, catatan presensi diterapkan.
func (s *Service) ReviewCorrection(ctx context.Context, companyID, correctionID uuid.UUID, a approval.Actor, approve bool, note string) (Correction, error) {
	accountID := a.AccountID
	status := "rejected"
	if approve {
		status = "approved"
	}
	var c Correction
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var employeeID uuid.UUID
		var date string
		var curStatus string
		var inAt, outAt *time.Time
		err := tx.QueryRow(ctx, `SELECT employee_id, to_char(date,'YYYY-MM-DD'), status, check_in_at, check_out_at FROM attendance_corrections WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, correctionID).
			Scan(&employeeID, &date, &curStatus, &inAt, &outAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if curStatus != "pending" {
			return ErrInvalidState
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeCorrection, correctionID, approve, note)
		if err != nil {
			return err
		}
		if done {
			if approve {
				_, err := tx.Exec(ctx, `INSERT INTO attendance_records (company_id, employee_id, date, check_in_at, check_out_at, source, note)
				VALUES ($1,$2,$3::date,$4,$5,'correction',$6)
				ON CONFLICT (company_id, employee_id, date) DO UPDATE SET
					check_in_at = COALESCE(EXCLUDED.check_in_at, attendance_records.check_in_at),
					check_out_at = COALESCE(EXCLUDED.check_out_at, attendance_records.check_out_at),
					source = 'correction',
					updated_at = now()`,
					companyID, employeeID, date, inAt, outAt, strings.TrimSpace(note))
				if err != nil {
					return err
				}
				if err := recalcRecord(ctx, tx, companyID, employeeID, date); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE attendance_corrections SET status=$1, reviewed_by=$2, reviewed_at=now(), review_note=NULLIF($3,'') WHERE company_id=$4 AND id=$5`,
				status, accountID, strings.TrimSpace(note), companyID, correctionID); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.correction."+status, "attendance_correction", correctionID.String(), map[string]any{"employee_id": employeeID, "date": date}); err != nil {
				return err
			}
		}
		c, err = scanCorrection(tx.QueryRow(ctx, `SELECT `+correctionCols+`
			FROM attendance_corrections c JOIN employees e ON e.id=c.employee_id WHERE c.company_id=$1 AND c.id=$2`, companyID, correctionID))
		return err
	})
	return c, err
}

// recalcRecord menghitung ulang work_minutes dan status terlambat sebuah catatan presensi
// setelah jamnya diubah (koreksi disetujui atau impor).
func recalcRecord(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, date string) error {
	// Hitung ulang durasi kerja bila kedua jam tersedia.
	if err := tx.QueryRow(ctx, `UPDATE attendance_records r SET work_minutes = GREATEST(0, ROUND((EXTRACT(EPOCH FROM (check_out_at - check_in_at))
		- GREATEST(COALESCE((SELECT SUM(EXTRACT(EPOCH FROM (b.ended_at - b.started_at))) FROM attendance_breaks b
			WHERE b.company_id=r.company_id AND b.employee_id=r.employee_id AND b.date=r.date AND b.ended_at IS NOT NULL),0),
			COALESCE((SELECT s.break_minutes*60 FROM shifts s WHERE s.company_id=r.company_id
				AND s.id=COALESCE(r.shift_id,(SELECT e.shift_id FROM employees e WHERE e.id=r.employee_id))),0)))/60)::int)
	WHERE company_id=$1 AND employee_id=$2 AND date=$3::date AND check_in_at IS NOT NULL AND check_out_at IS NOT NULL RETURNING id`, companyID, employeeID, date).Scan(new(uuid.UUID)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Hitung ulang status terlambat dari jam masuk hasil koreksi dan shift karyawan.
	var actualIn *time.Time
	var shiftID *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT r.check_in_at, COALESCE(r.shift_id, e.shift_id) FROM attendance_records r JOIN employees e ON e.id=r.employee_id WHERE r.company_id=$1 AND r.employee_id=$2 AND r.date=$3::date`, companyID, employeeID, date).Scan(&actualIn, &shiftID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if actualIn != nil {
		sh, err := shiftInfoTx(ctx, tx, companyID, shiftID)
		if err != nil {
			return err
		}
		late, checkInStatus := lateInfo(sh, date, *actualIn)
		if _, err := tx.Exec(ctx, `UPDATE attendance_records SET late_minutes=$4, check_in_status=$5 WHERE company_id=$1 AND employee_id=$2 AND date=$3::date`, companyID, employeeID, date, late, checkInStatus); err != nil {
			return err
		}
	}
	return nil
}

const correctionCols = `c.id, c.employee_id, e.name, to_char(c.date,'YYYY-MM-DD'), c.check_in_at, c.check_out_at, c.reason, c.status, COALESCE(c.review_note,''), c.attachment IS NOT NULL, c.created_at`

func scanCorrection(row pgx.Row) (Correction, error) {
	var c Correction
	err := row.Scan(&c.ID, &c.EmployeeID, &c.EmployeeName, &c.Date, &c.CheckInAt, &c.CheckOutAt, &c.Reason, &c.Status, &c.ReviewNote, &c.HasAttach, &c.CreatedAt)
	return c, err
}

// Summary angka dasbor HR untuk hari ini.
func (s *Service) Summary(ctx context.Context, companyID uuid.UUID) (Summary, error) {
	date := clock.Now().In(clock.Jakarta()).Format("2006-01-02")
	sum := Summary{Date: date}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM employees WHERE company_id=$1 AND status='active'`, companyID).Scan(&sum.ActiveEmployees); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE check_in_at IS NOT NULL), count(*) FILTER (WHERE late_minutes > 0), count(*) FILTER (WHERE check_out_at IS NOT NULL)
			FROM attendance_records WHERE company_id=$1 AND date=$2::date`, companyID, date).Scan(&sum.Present, &sum.Late, &sum.CheckedOut); err != nil {
			return err
		}
		if sum.NotPresent = sum.ActiveEmployees - sum.Present; sum.NotPresent < 0 {
			sum.NotPresent = 0
		}
		return nil
	})
	return sum, err
}

// PendingCorrectionsCount dipakai dasbor HR.
func (s *Service) PendingCorrectionsCount(ctx context.Context, companyID uuid.UUID) (int, error) {
	var n int
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM attendance_corrections WHERE company_id=$1 AND status='pending'`, companyID).Scan(&n)
	})
	return n, err
}

// ---- Time tracker dasar ----

func (s *Service) StartTimer(ctx context.Context, companyID, accountID uuid.UUID, task, note string, taskID, clientID *uuid.UUID) (TimeEntry, error) {
	task = strings.TrimSpace(task)
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return TimeEntry{}, err
	}
	var te TimeEntry
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Bila tugas dipilih tanpa judul, ambil judul & klien dari tabel tasks.
		if taskID != nil && (*taskID != uuid.Nil) {
			var title string
			var cid *uuid.UUID
			err := tx.QueryRow(ctx, `SELECT title, client_id FROM tasks WHERE company_id=$1 AND id=$2`, companyID, *taskID).Scan(&title, &cid)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if task == "" {
				task = title
			}
			if clientID == nil {
				clientID = cid
			}
		}
		e := validate.Errors{}
		validate.Required(e, "task", task)
		validate.MaxLen(e, "task", task, 200)
		if !e.OK() {
			return &InputError{Fields: e}
		}
		return tx.QueryRow(ctx, `INSERT INTO time_entries (company_id, employee_id, task, note, task_id, client_id) VALUES ($1,$2,$3,NULLIF($4,''),$5,$6)
			RETURNING id, employee_id, task, COALESCE(note,''), task_id, client_id, started_at, ended_at`, companyID, ref.ID, task, strings.TrimSpace(note), taskID, clientID).
			Scan(&te.ID, &te.EmployeeID, &te.Task, &te.Note, &te.TaskID, &te.ClientID, &te.StartedAt, &te.EndedAt)
	})
	te.EmployeeName = ref.Name
	return te, err
}

func (s *Service) StopTimer(ctx context.Context, companyID, accountID, entryID uuid.UUID) (TimeEntry, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return TimeEntry{}, err
	}
	var te TimeEntry
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE time_entries SET ended_at=now() WHERE company_id=$1 AND id=$2 AND employee_id=$3 AND ended_at IS NULL
			RETURNING id, employee_id, task, COALESCE(note,''), task_id, client_id, started_at, ended_at`, companyID, entryID, ref.ID).
			Scan(&te.ID, &te.EmployeeID, &te.Task, &te.Note, &te.TaskID, &te.ClientID, &te.StartedAt, &te.EndedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err == nil && te.EndedAt != nil {
		m := roundMin(te.EndedAt.Sub(te.StartedAt))
		if m < 0 {
			m = 0
		}
		te.Minutes = &m
	}
	te.EmployeeName = ref.Name
	return te, err
}

func (s *Service) ListTimers(ctx context.Context, companyID, accountID uuid.UUID, all bool) ([]TimeEntry, error) {
	out := []TimeEntry{}
	var ownID uuid.UUID
	if !all {
		ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
		if err != nil {
			return nil, err
		}
		ownID = ref.ID
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id, t.employee_id, e.name, t.task, COALESCE(t.note,''), t.task_id, t.client_id, t.started_at, t.ended_at
			FROM time_entries t JOIN employees e ON e.id=t.employee_id
			WHERE t.company_id=$1 AND ($2::uuid IS NULL OR t.employee_id=$2) ORDER BY t.started_at DESC LIMIT 100`, companyID, nullableUUID(ownID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var te TimeEntry
			if err := rows.Scan(&te.ID, &te.EmployeeID, &te.EmployeeName, &te.Task, &te.Note, &te.TaskID, &te.ClientID, &te.StartedAt, &te.EndedAt); err != nil {
				return err
			}
			if te.EndedAt != nil {
				m := roundMin(te.EndedAt.Sub(te.StartedAt))
				if m < 0 {
					m = 0
				}
				te.Minutes = &m
			}
			out = append(out, te)
		}
		return rows.Err()
	})
	return out, err
}

func nullableUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
