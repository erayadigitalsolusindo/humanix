package attendance

// Laporan kehadiran harian & bulanan: satu status per karyawan per tanggal, termasuk yang tidak presensi.

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/table"
)

// Status hari: present | late | leave | absent | holiday | off | waiting (hari ini, belum masuk) | upcoming.
type ReportDay struct {
	Date              string        `json:"date"`
	Status            string        `json:"status"`
	CheckInAt         *time.Time    `json:"check_in_at,omitempty"`
	CheckOutAt        *time.Time    `json:"check_out_at,omitempty"`
	LateMinutes       int           `json:"late_minutes,omitempty"`
	EarlyLeaveMinutes int           `json:"early_leave_minutes,omitempty"`
	WorkMinutes       int           `json:"work_minutes,omitempty"`
	Leave             string        `json:"leave,omitempty"` // jenis cuti/izin yang disetujui di tanggal ini, juga bila tetap hadir
	CheckOutAuto      bool          `json:"check_out_auto,omitempty"`
	WFH               bool          `json:"wfh,omitempty"`
	Breaks            []ReportBreak `json:"breaks,omitempty"`
}

type ReportBreak struct {
	Reason    string     `json:"reason"` // ibadah | makan | pribadi | lainnya
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"` // kosong = masih istirahat
}

type ReportTotals struct {
	Present     int `json:"present"` // termasuk terlambat
	Late        int `json:"late"`
	LateMinutes int `json:"late_minutes"`
	EarlyLeave  int `json:"early_leave"`
	Leave       int `json:"leave"`
	Absent      int `json:"absent"`
	WorkMinutes int `json:"work_minutes"`
}

type ReportEmployee struct {
	ID         uuid.UUID    `json:"id"`
	EmployeeNo string       `json:"employee_no"`
	Name       string       `json:"name"`
	Department string       `json:"department"`
	Position   string       `json:"position"`
	ShiftName  string       `json:"shift_name"`
	ShiftStart string       `json:"shift_start"`
	ShiftEnd   string       `json:"shift_end"`
	Days       []ReportDay  `json:"days"` // hanya tanggal selama masa kerja
	Totals     ReportTotals `json:"totals"`
}

type Report struct {
	From        string            `json:"from"`
	To          string            `json:"to"`
	Today       string            `json:"today"`
	Holidays    map[string]string `json:"holidays"`
	Departments []ReportRef       `json:"departments"`
	Employees   []ReportEmployee  `json:"employees"`
}

type ReportRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// dayStatus: presensi menang atas segalanya; hari kerja tanpa presensi dan tanpa cuti baru alpa setelah harinya lewat.
func dayStatus(checkedIn, late, holiday, workday, onLeave bool, date, today string) string {
	switch {
	case checkedIn && late:
		return "late"
	case checkedIn:
		return "present"
	case holiday:
		return "holiday"
	case !workday:
		return "off"
	case onLeave:
		return "leave"
	case date > today:
		return "upcoming"
	case date == today:
		return "waiting"
	}
	return "absent"
}

func (t *ReportTotals) add(d ReportDay) {
	switch d.Status {
	case "late":
		t.Late++
		t.Present++
	case "present":
		t.Present++
	case "leave":
		t.Leave++
	case "absent":
		t.Absent++
	}
	if d.EarlyLeaveMinutes > 0 {
		t.EarlyLeave++
	}
	t.LateMinutes += d.LateMinutes
	t.WorkMinutes += d.WorkMinutes
}

func (s *Service) Report(ctx context.Context, companyID uuid.UUID, from, to time.Time, departmentID *uuid.UUID) (Report, error) {
	f, t := from.Format(time.DateOnly), to.Format(time.DateOnly)
	out := Report{From: f, To: t, Today: clock.DateIn(clock.Now(), clock.Jakarta()), Holidays: map[string]string{}, Employees: []ReportEmployee{}}
	type key struct {
		emp  uuid.UUID
		date string
	}
	type leave struct {
		name string
		away bool // false = izin datang terlambat / pulang cepat: tetap wajib hadir
	}
	records, leaves, breaks := map[key]ReportDay{}, map[key]leave{}, map[key][]ReportBreak{}
	type period struct {
		join, end string
		workDays  []int
	}
	periods := []period{}

	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name FROM departments WHERE company_id=$1 AND is_active ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		if out.Departments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ReportRef]); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `SELECT to_char(date,'YYYY-MM-DD'), name FROM holidays WHERE company_id=$1 AND date BETWEEN $2::date AND $3::date`, companyID, f, t)
		if err != nil {
			return err
		}
		var date, name string
		if _, err := pgx.ForEachRow(rows, []any{&date, &name}, func() error { out.Holidays[date] = name; return nil }); err != nil {
			return err
		}

		// Karyawan keluar tetap tampil sampai tanggal keluarnya (kosong = saat dinonaktifkan).
		rows, err = tx.Query(ctx, `SELECT * FROM (
				SELECT e.id, e.employee_no, e.name, COALESCE(d.name,''), COALESCE(p.name,''), COALESCE(sh.name,''),
					COALESCE(to_char(sh.start_time,'HH24:MI'),''), COALESCE(to_char(sh.end_time,'HH24:MI'),''), sh.work_days,
					to_char(e.join_date,'YYYY-MM-DD') AS join_date,
					CASE WHEN e.status='active' THEN '9999-12-31' ELSE to_char(COALESCE(e.end_date, (e.updated_at AT TIME ZONE 'Asia/Jakarta')::date),'YYYY-MM-DD') END AS end_date
				FROM employees e
				LEFT JOIN departments d ON d.id=e.department_id
				LEFT JOIN positions p ON p.id=e.position_id
				LEFT JOIN shifts sh ON sh.id=e.shift_id
				WHERE e.company_id=$1 AND ($2::uuid IS NULL OR e.department_id=$2)
			) x WHERE x.join_date <= $4 AND x.end_date >= $3 ORDER BY x.name, x.employee_no`, companyID, departmentID, f, t)
		if err != nil {
			return err
		}
		var e ReportEmployee
		var p period
		if _, err := pgx.ForEachRow(rows, []any{&e.ID, &e.EmployeeNo, &e.Name, &e.Department, &e.Position, &e.ShiftName, &e.ShiftStart, &e.ShiftEnd, &p.workDays, &p.join, &p.end}, func() error {
			out.Employees = append(out.Employees, e)
			periods = append(periods, p)
			p.workDays = nil
			return nil
		}); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `SELECT employee_id, to_char(date,'YYYY-MM-DD'), check_in_at, check_out_at, late_minutes, early_leave_minutes, work_minutes, check_out_auto,
				(check_in_location_id IS NULL AND check_in_distance_m IS NOT NULL)
			FROM attendance_records WHERE company_id=$1 AND date BETWEEN $2::date AND $3::date`, companyID, f, t)
		if err != nil {
			return err
		}
		var empID uuid.UUID
		var d ReportDay
		if _, err := pgx.ForEachRow(rows, []any{&empID, &d.Date, &d.CheckInAt, &d.CheckOutAt, &d.LateMinutes, &d.EarlyLeaveMinutes, &d.WorkMinutes, &d.CheckOutAuto, &d.WFH}, func() error {
			records[key{empID, d.Date}] = d
			d.CheckInAt, d.CheckOutAt = nil, nil
			return nil
		}); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `SELECT employee_id, to_char(date,'YYYY-MM-DD'), reason, started_at, ended_at
			FROM attendance_breaks WHERE company_id=$1 AND date BETWEEN $2::date AND $3::date ORDER BY started_at`, companyID, f, t)
		if err != nil {
			return err
		}
		var b ReportBreak
		if _, err := pgx.ForEachRow(rows, []any{&empID, &date, &b.Reason, &b.StartedAt, &b.EndedAt}, func() error {
			k := key{empID, date}
			breaks[k] = append(breaks[k], b)
			b.EndedAt = nil
			return nil
		}); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `SELECT r.employee_id, to_char(g::date,'YYYY-MM-DD'), lt.name, r.duration NOT IN ('late_arrival','early_leave')
			FROM leave_requests r JOIN leave_types lt ON lt.id=r.leave_type_id
			CROSS JOIN LATERAL generate_series(GREATEST(r.start_date,$2::date)::timestamp, LEAST(r.end_date,$3::date)::timestamp, interval '1 day') g
			WHERE r.company_id=$1 AND r.status='approved' AND r.start_date <= $3::date AND r.end_date >= $2::date`, companyID, f, t)
		if err != nil {
			return err
		}
		var l leave
		_, err = pgx.ForEachRow(rows, []any{&empID, &date, &l.name, &l.away}, func() error {
			if k := (key{empID, date}); !leaves[k].away {
				leaves[k] = l
			}
			return nil
		})
		return err
	})
	if err != nil {
		return out, err
	}

	for i := range out.Employees {
		e, p := &out.Employees[i], periods[i]
		e.Days = []ReportDay{}
		for at := from; !at.After(to); at = at.AddDate(0, 0, 1) {
			date := at.Format(time.DateOnly)
			if date < p.join || date > p.end {
				continue
			}
			k := key{e.ID, date}
			d, l := records[k], leaves[k]
			_, holiday := out.Holidays[date]
			d.Date, d.Leave, d.Breaks = date, l.name, breaks[k]
			d.Status = dayStatus(d.CheckInAt != nil, d.LateMinutes > 0, holiday, org.IsWorkday(p.workDays, at), l.away, date, out.Today)
			e.Totals.add(d)
			e.Days = append(e.Days, d)
		}
	}
	return out, nil
}

// Kode sel ekspor bulanan; status lain kosong.
var reportCodes = map[string]string{"present": "H", "late": "T", "leave": "C", "absent": "A", "holiday": "L", "off": "-"}

func reportTable(rep Report, from, to time.Time) ([]string, [][]string) {
	header := []string{"employee_no", "name", "department"}
	column := map[string]int{}
	for at := from; !at.After(to); at = at.AddDate(0, 0, 1) {
		column[at.Format(time.DateOnly)] = len(header)
		header = append(header, at.Format("02/01"))
	}
	first := len(header)
	header = append(header, "hadir", "terlambat", "menit_terlambat", "pulang_cepat", "cuti", "alpa", "jam_kerja")
	rows := make([][]string, len(rep.Employees))
	for i, e := range rep.Employees {
		row := make([]string, first, len(header))
		row[0], row[1], row[2] = e.EmployeeNo, e.Name, e.Department
		for _, d := range e.Days {
			row[column[d.Date]] = reportCodes[d.Status]
		}
		t := e.Totals
		for _, n := range []int{t.Present, t.Late, t.LateMinutes, t.EarlyLeave, t.Leave, t.Absent} {
			row = append(row, strconv.Itoa(n))
		}
		rows[i] = append(row, strconv.FormatFloat(float64(t.WorkMinutes)/60, 'f', 2, 64))
	}
	return header, rows
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	from, e1 := time.Parse(time.DateOnly, q.Get("from"))
	to, e2 := time.Parse(time.DateOnly, q.Get("to"))
	if e1 != nil || e2 != nil || to.Before(from) || to.Sub(from) > 30*24*time.Hour {
		writeErr(w, &InputError{Fields: map[string]string{"from": "from/to YYYY-MM-DD, maksimal 31 hari"}})
		return
	}
	var dept *uuid.UUID
	if raw := strings.TrimSpace(q.Get("department_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "department_id tidak valid.", nil)
			return
		}
		dept = &id
	}
	rep, err := h.svc.Report(r.Context(), p.CompanyID, from, to, dept)
	if err != nil {
		writeErr(w, err)
		return
	}
	if format := q.Get("format"); format == "csv" || format == "xlsx" {
		header, rows := reportTable(rep, from, to)
		if err := table.Write(w, format, "rekap-kehadiran-"+rep.From+"-"+rep.To+".csv", header, rows); err != nil {
			writeErr(w, err)
		}
		return
	}
	httpx.JSON(w, http.StatusOK, rep)
}
