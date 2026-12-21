package attendance

// HR-ATT-19 impor & ekspor presensi (CSV/Excel) dan HR-ATT-12 impor log mesin fingerprint (format umum ZKTeco).

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
)

const maxImportRows = 20000

// ImportRow satu baris presensi hasil parse; jam dalam WIB.
type ImportRow struct {
	Line       int
	EmployeeNo string
	Date       string
	CheckIn    *time.Time
	CheckOut   *time.Time
	Note       string
}

type ImportIssue struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type ImportReport struct {
	Total    int           `json:"total"`
	Valid    int           `json:"valid"`
	Imported int           `json:"imported"`
	DryRun   bool          `json:"dry_run"`
	Errors   []ImportIssue `json:"errors"`
}

// ImportInput: content = teks CSV / log mesin, atau data URL/base64 berkas .xlsx (format=xlsx).
type ImportInput struct {
	Format    string `json:"format"`
	Content   string `json:"content"`
	DryRun    bool   `json:"dry_run"`
	Overwrite bool   `json:"overwrite"`
}

func atJakarta(date, hhmm string) (*time.Time, bool) {
	hhmm = strings.TrimSpace(hhmm)
	if hhmm == "" {
		return nil, true
	}
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, date+" "+hhmm, clock.Jakarta()); err == nil {
			return &t, true
		}
	}
	return nil, false
}

// parseTable membaca baris tabel berjudul: employee_no, date, check_in, check_out, note (kolom lain diabaikan).
func parseTable(rows [][]string) ([]ImportRow, []ImportIssue) {
	if len(rows) == 0 {
		return nil, []ImportIssue{{Row: 1, Message: "berkas kosong"}}
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, need := range []string{"employee_no", "date"} {
		if _, ok := idx[need]; !ok {
			return nil, []ImportIssue{{Row: 1, Message: "kolom " + need + " wajib ada"}}
		}
	}
	get := func(rec []string, col string) string {
		if i, ok := idx[col]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var out []ImportRow
	var issues []ImportIssue
	for n, rec := range rows[1:] {
		line := n + 2
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		r := ImportRow{Line: line, EmployeeNo: get(rec, "employee_no"), Date: get(rec, "date"), Note: get(rec, "note")}
		if _, err := time.Parse("2006-01-02", r.Date); err != nil {
			issues = append(issues, ImportIssue{Row: line, Message: "date harus YYYY-MM-DD"})
			continue
		}
		in, ok1 := atJakarta(r.Date, get(rec, "check_in"))
		outT, ok2 := atJakarta(r.Date, get(rec, "check_out"))
		if !ok1 || !ok2 {
			issues = append(issues, ImportIssue{Row: line, Message: "check_in/check_out harus HH:MM"})
			continue
		}
		if in == nil && outT == nil {
			issues = append(issues, ImportIssue{Row: line, Message: "isi minimal check_in atau check_out"})
			continue
		}
		if in != nil && outT != nil && !outT.After(*in) {
			t := outT.AddDate(0, 0, 1) // shift lewat tengah malam
			outT = &t
		}
		r.CheckIn, r.CheckOut = in, outT
		out = append(out, r)
	}
	return out, issues
}

var deviceLayouts = []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006/01/02 15:04:05", "2006/01/02 15:04", "02/01/2006 15:04:05", "02/01/2006 15:04", "02-01-2006 15:04:05", "02-01-2006 15:04"}

func parseDeviceTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range deviceLayouts {
		if t, err := time.ParseInLocation(l, s, clock.Jakarta()); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseDeviceLog membaca log mesin: tiap baris "PIN<sep>tanggal jam[<sep>...]", sep = tab/koma/titik koma
// (attlog.dat ZKTeco atau ekspor CSV "No,Waktu"). Pemindaian per PIN+tanggal: pertama = masuk, terakhir = pulang.
// shortcut: shift lewat tengah malam terpecah dua tanggal; untuk shift malam pakai impor tabel/koreksi.
func parseDeviceLog(text string) ([]ImportRow, []ImportIssue) {
	type key struct{ pin, date string }
	punches := map[key][]time.Time{}
	firstLine := map[key]int{}
	var issues []ImportIssue
	for n, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" {
			continue
		}
		f := strings.FieldsFunc(line, func(r rune) bool { return r == '\t' || r == ',' || r == ';' })
		if len(f) == 0 {
			continue
		}
		pin := strings.Trim(strings.TrimSpace(f[0]), `"`)
		var at time.Time
		found := false
		for i := 1; i < len(f) && !found; i++ {
			cell := strings.Trim(strings.TrimSpace(f[i]), `"`)
			if at, found = parseDeviceTime(cell); !found && i+1 < len(f) {
				at, found = parseDeviceTime(cell + " " + strings.Trim(strings.TrimSpace(f[i+1]), `"`))
			}
		}
		if !found || pin == "" {
			if n > 0 { // baris pertama tanpa waktu = judul kolom
				issues = append(issues, ImportIssue{Row: n + 1, Message: "baris tidak dikenali (PIN dan tanggal jam)"})
			}
			continue
		}
		k := key{pin, at.Format("2006-01-02")}
		if _, ok := firstLine[k]; !ok {
			firstLine[k] = n + 1
		}
		punches[k] = append(punches[k], at)
	}
	out := make([]ImportRow, 0, len(punches))
	for k, ts := range punches {
		sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
		in := ts[0]
		r := ImportRow{Line: firstLine[k], EmployeeNo: k.pin, Date: k.date, CheckIn: &in, Note: "mesin absensi"}
		if last := ts[len(ts)-1]; len(ts) > 1 && last.Sub(in) >= time.Minute {
			r.CheckOut = &last
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out, issues
}

func decodeXLSX(content string) ([][]string, error) {
	if i := strings.Index(content, ","); strings.HasPrefix(content, "data:") && i > 0 {
		content = content[i+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.GetRows(f.GetSheetName(0))
}

// ImportRecords menyimpan baris presensi. overwrite=false: jam yang sudah ada tidak ditimpa (hanya mengisi yang kosong).
func (s *Service) ImportRecords(ctx context.Context, companyID, accountID uuid.UUID, rows []ImportRow, issues []ImportIssue, source string, dryRun, overwrite bool) (ImportReport, error) {
	rep := ImportReport{Total: len(rows) + len(issues), DryRun: dryRun, Errors: issues}
	if rep.Errors == nil {
		rep.Errors = []ImportIssue{}
	}
	if len(rows) > maxImportRows {
		return rep, &InputError{Fields: map[string]string{"content": "maksimal 20.000 baris per impor"}}
	}
	type emp struct {
		id    uuid.UUID
		shift *uuid.UUID
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		byNo := map[string]emp{}
		erows, err := tx.Query(ctx, `SELECT employee_no, id, shift_id FROM employees WHERE company_id=$1 AND status='active'`, companyID)
		if err != nil {
			return err
		}
		for erows.Next() {
			var no string
			var e emp
			if err := erows.Scan(&no, &e.id, &e.shift); err != nil {
				erows.Close()
				return err
			}
			byNo[no] = e
			byNo["#"+strings.TrimLeft(no, "0")] = e // PIN mesin sering tanpa nol di depan
		}
		erows.Close()
		if err := erows.Err(); err != nil {
			return err
		}
		for _, r := range rows {
			e, ok := byNo[r.EmployeeNo]
			if !ok {
				e, ok = byNo["#"+strings.TrimLeft(r.EmployeeNo, "0")]
			}
			if !ok {
				rep.Errors = append(rep.Errors, ImportIssue{Row: r.Line, Message: "karyawan aktif dengan nomor " + r.EmployeeNo + " tidak ditemukan"})
				continue
			}
			rep.Valid++
			if dryRun {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO attendance_records AS a (company_id, employee_id, date, shift_id, check_in_at, check_out_at, source, note)
				VALUES ($1,$2,$3::date,$4,$5,$6,$7,NULLIF($8,''))
				ON CONFLICT (company_id, employee_id, date) DO UPDATE SET
					check_in_at = CASE WHEN $9 THEN COALESCE(EXCLUDED.check_in_at, a.check_in_at) ELSE COALESCE(a.check_in_at, EXCLUDED.check_in_at) END,
					check_out_at = CASE WHEN $9 THEN COALESCE(EXCLUDED.check_out_at, a.check_out_at) ELSE COALESCE(a.check_out_at, EXCLUDED.check_out_at) END,
					source = CASE WHEN $9 THEN EXCLUDED.source ELSE a.source END,
					updated_at = now()`,
				companyID, e.id, r.Date, e.shift, r.CheckIn, r.CheckOut, source, r.Note, overwrite); err != nil {
				return err
			}
			if err := recalcRecord(ctx, tx, companyID, e.id, r.Date); err != nil {
				return err
			}
			rep.Imported++
		}
		if dryRun {
			return nil
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.import", "attendance", "", map[string]any{
			"source": source, "imported": rep.Imported, "errors": len(rep.Errors), "overwrite": overwrite})
	})
	sort.Slice(rep.Errors, func(i, j int) bool { return rep.Errors[i].Row < rep.Errors[j].Row })
	return rep, err
}

var exportHeader = []string{"employee_no", "employee_name", "department", "date", "shift", "check_in", "check_out", "late_minutes", "early_leave_minutes", "work_minutes", "source", "note"}

// ExportRows: baris ekspor presensi (jam HH:MM WIB); kolom sama dengan format impor.
func (s *Service) ExportRows(ctx context.Context, companyID uuid.UUID, from, to string, departmentID *uuid.UUID) ([][]string, error) {
	var out [][]string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.employee_no, e.name, COALESCE(d.name,''), to_char(r.date,'YYYY-MM-DD'), COALESCE(sh.name,''),
				COALESCE(to_char(r.check_in_at AT TIME ZONE 'Asia/Jakarta','HH24:MI'),''), COALESCE(to_char(r.check_out_at AT TIME ZONE 'Asia/Jakarta','HH24:MI'),''),
				r.late_minutes::text, r.early_leave_minutes::text, r.work_minutes::text, r.source, COALESCE(r.note,'')
			FROM attendance_records r JOIN employees e ON e.id=r.employee_id
			LEFT JOIN departments d ON d.id=e.department_id LEFT JOIN shifts sh ON sh.id=r.shift_id
			WHERE r.company_id=$1 AND r.date BETWEEN $2::date AND $3::date AND ($4::uuid IS NULL OR e.department_id=$4)
			ORDER BY r.date, e.employee_no`, companyID, from, to, departmentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			rec := make([]string, len(exportHeader))
			dst := make([]any, len(rec))
			for i := range rec {
				dst[i] = &rec[i]
			}
			if err := rows.Scan(dst...); err != nil {
				return err
			}
			out = append(out, rec)
		}
		return rows.Err()
	})
	return out, err
}

func (h *Handler) importTable(w http.ResponseWriter, r *http.Request) { h.importAny(w, r, false) }

func (h *Handler) importDevice(w http.ResponseWriter, r *http.Request) { h.importAny(w, r, true) }

func (h *Handler) importAny(w http.ResponseWriter, r *http.Request, device bool) {
	p, _ := auth.From(r.Context())
	var in ImportInput
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (maks 4 MB).", nil)
		return
	}
	if strings.TrimSpace(in.Content) == "" {
		writeErr(w, &InputError{Fields: map[string]string{"content": "wajib diisi"}})
		return
	}
	var rows []ImportRow
	var issues []ImportIssue
	source := "import"
	switch {
	case device:
		source = "device"
		rows, issues = parseDeviceLog(in.Content)
	case strings.EqualFold(in.Format, "xlsx"):
		table, err := decodeXLSX(in.Content)
		if err != nil {
			writeErr(w, &InputError{Fields: map[string]string{"content": "berkas Excel tidak terbaca"}})
			return
		}
		rows, issues = parseTable(table)
	default:
		cr := csv.NewReader(strings.NewReader(in.Content))
		cr.FieldsPerRecord = -1
		cr.TrimLeadingSpace = true
		table, err := cr.ReadAll()
		if err != nil {
			writeErr(w, &InputError{Fields: map[string]string{"content": "CSV tidak valid: " + err.Error()}})
			return
		}
		rows, issues = parseTable(table)
	}
	rep, err := h.svc.ImportRecords(r.Context(), p.CompanyID, p.AccountID, rows, issues, source, in.DryRun, in.Overwrite)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rep)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	fd, e1 := time.Parse("2006-01-02", from)
	td, e2 := time.Parse("2006-01-02", to)
	if e1 != nil || e2 != nil || td.Before(fd) || td.Sub(fd) > 92*24*time.Hour {
		writeErr(w, &InputError{Fields: map[string]string{"from": "from/to YYYY-MM-DD, maksimal 93 hari"}})
		return
	}
	var dept *uuid.UUID
	if id, err := uuid.Parse(q.Get("department_id")); err == nil {
		dept = &id
	}
	rows, err := h.svc.ExportRows(r.Context(), p.CompanyID, from, to, dept)
	if err != nil {
		writeErr(w, err)
		return
	}
	name := "presensi-" + from + "-" + to
	if strings.EqualFold(q.Get("format"), "xlsx") {
		data, err := xlsxTable(exportHeader, rows)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
		_, _ = w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write(exportHeader)
	_ = cw.WriteAll(rows)
}

// xlsxTable: semua sel sebagai teks agar nomor karyawan berawalan 0 tidak berubah.
func xlsxTable(header []string, rows [][]string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for i, rec := range append([][]string{header}, rows...) {
		cells := make([]any, len(rec))
		for j, v := range rec {
			cells[j] = v
		}
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return nil, err
		}
		if err := f.SetSheetRow(sheet, cell, &cells); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

