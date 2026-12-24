package kpi

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/db"
)

// testTargets: target & realisasi, sumber otomatis, cakupan departemen, salinan definisi, dan pemantauan.
// Dipanggil TestKPIDB. Data presensi di Maret 2026 (sudah lewat, 22 hari kerja).
func testTargets(ctx context.Context, t *testing.T, svc *Service, app *pgxpool.Pool, co, acc, emp1, emp2 uuid.UUID) {
	t.Helper()
	var dept uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO departments (company_id, code, name) VALUES ($1,'FARM','Farmasi') RETURNING id`, co).Scan(&dept); err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE employees SET join_date='2026-01-01', department_id=CASE WHEN id=$2 THEN $3::uuid END WHERE company_id=$1`,
			// 2 Maret libur + 21 hari wajib; hadir 2–23 Maret hari kerja (15 hari setelah libur), 3 di antaranya telat.
			`INSERT INTO holidays (company_id, date, name) SELECT $1,'2026-03-02','Libur' WHERE $2::uuid IS NOT NULL AND $3::uuid IS NOT NULL`,
			`INSERT INTO attendance_records (company_id, employee_id, date, check_in_at, late_minutes)
				SELECT $1, $2, d::date, d, CASE WHEN d < '2026-03-06' THEN 10 ELSE 0 END FROM generate_series('2026-03-03'::timestamp,'2026-03-23','1 day') d
				WHERE EXTRACT(ISODOW FROM d) < 6 AND $3::uuid IS NOT NULL`,
			`INSERT INTO tasks (company_id, title, status, due_date, assigned_employee_id)
				SELECT $1, 'Tugas', s, '2026-03-10', $2 FROM unnest(ARRAY['done','done','done','todo']) s WHERE $3::uuid IS NOT NULL`,
		} {
			if _, err := tx.Exec(ctx, q, co, emp1, dept); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed target: %v", err)
	}
	f := func(v float64) *float64 { return &v }
	mk := func(in IndicatorInput) Indicator {
		t.Helper()
		x, err := svc.CreateIndicator(ctx, co, acc, in)
		if err != nil {
			t.Fatalf("indikator %s: %v", in.Code, err)
		}
		return x
	}
	for _, bad := range []IndicatorInput{
		{Code: "B1", Name: "x", Target: f(0)}, {Code: "B2", Name: "x", Target: f(-1), Direction: "lower"},
		{Code: "B3", Name: "x", Source: "lain"}, {Code: "B4", Name: "x", Source: "tasks", Target: f(101)},
		{Code: "B5", Name: "x", DepartmentID: ptrUUID(uuid.New())},
	} {
		if _, err := svc.CreateIndicator(ctx, co, acc, bad); !isInputErr(err) {
			t.Errorf("%s harus InputError, dapat %v", bad.Code, err)
		}
	}
	hadir := mk(IndicatorInput{Code: "HADIR", Name: "Kehadiran", Weight: 50, Source: "attendance"})
	telat := mk(IndicatorInput{Code: "TELAT", Name: "Tepat waktu", Weight: 10, Source: "punctuality"})
	tugas := mk(IndicatorInput{Code: "TUGAS", Name: "Tugas selesai", Weight: 10, Source: "tasks"})
	komplain := mk(IndicatorInput{Code: "KOMPLAIN", Name: "Komplain", Weight: 30, Target: f(4), Direction: "lower", DepartmentID: &dept})
	if hadir.Unit != "%" || *hadir.Target != 100 || komplain.DepartmentName != "Farmasi" {
		t.Fatalf("nilai bawaan indikator salah: %+v %+v", hadir, komplain)
	}

	items, err := svc.FormItems(ctx, co, emp1, "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]EvaluationItem{}
	for _, it := range items {
		got[*it.IndicatorID] = it
	}
	// 15 dari 21 hari = 71,43; tepat waktu 12 dari 15 = 80; tugas 3 dari 4 = 75.
	for id, want := range map[uuid.UUID]float64{hadir.ID: 71.43, telat.ID: 80, tugas.ID: 75} {
		if a := got[id].Actual; a == nil || *a != want {
			t.Errorf("realisasi %s salah: %+v", got[id].IndicatorName, got[id])
		}
	}
	if _, ok := got[komplain.ID]; !ok {
		t.Error("indikator departemen harus berlaku untuk karyawannya")
	}
	others, err := svc.FormItems(ctx, co, emp2, "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range others {
		if *it.IndicatorID == komplain.ID || (*it.IndicatorID == tugas.ID && it.Actual != nil) {
			t.Errorf("indikator tidak berlaku / tanpa data: %+v", it)
		}
	}

	in := EvaluationInput{EmployeeID: &emp1, Period: "2026-03", Items: []EvaluationItemInput{
		{IndicatorID: hadir.ID, Actual: f(100)}, {IndicatorID: komplain.ID, Actual: f(5)},
	}}
	ev, err := svc.CreateEvaluation(ctx, co, acc, in)
	// Realisasi otomatis dari klien diabaikan: (71*50 + 80*30) / 80 = 74,375.
	if err != nil || ev.TotalScore != 74.38 || ev.Grade != "C" {
		t.Fatalf("skor target salah: %+v err=%v", ev, err)
	}
	if _, err := svc.CreateEvaluation(ctx, co, acc, EvaluationInput{EmployeeID: &emp1, Period: "2026-02", Items: []EvaluationItemInput{{IndicatorID: komplain.ID}}}); !isInputErr(err) {
		t.Fatalf("realisasi kosong harus InputError, dapat %v", err)
	}
	// Target master berubah: penilaian lama tetap memakai salinannya.
	if _, err := svc.UpdateIndicator(ctx, co, acc, komplain.ID, IndicatorInput{Code: "KOMPLAIN", Name: "Komplain", Weight: 90, Target: f(1), Direction: "lower", DepartmentID: &dept}); err != nil {
		t.Fatal(err)
	}
	if ev, err = svc.UpdateEvaluation(ctx, co, acc, ev.ID, in); err != nil || ev.TotalScore != 74.38 {
		t.Fatalf("salinan definisi harus dipertahankan: %+v err=%v", ev, err)
	}

	sum, err := svc.Monitor(ctx, co, "", nil)
	if err != nil || sum.Period != "2026-03" || len(sum.Employees) != 2 || len(sum.Trend) != trendPeriods || len(sum.Indicators) != 2 {
		t.Fatalf("pemantauan salah: %+v err=%v", sum, err)
	}
	if a, b := sum.Employees[0], sum.Employees[1]; a.EmployeeID != emp1 || a.Score == nil || a.Department != "Farmasi" || b.EvaluationID != nil {
		t.Errorf("urutan karyawan salah: %+v", sum.Employees)
	}
	if last := sum.Trend[trendPeriods-1]; last.Name != "2026-03" || last.Count != 1 || *last.Average != 74.38 || sum.Trend[0].Average != nil {
		t.Errorf("tren salah: %+v", sum.Trend)
	}
	if next, err := svc.Monitor(ctx, co, "2026-04", &dept); err != nil || len(next.Employees) != 1 || next.Employees[0].PreviousScore == nil {
		t.Errorf("skor periode sebelumnya / saring departemen salah: %+v err=%v", next, err)
	}
	if err := svc.DeleteEvaluation(ctx, co, acc, ev.ID); err != nil {
		t.Fatal(err)
	}
}
