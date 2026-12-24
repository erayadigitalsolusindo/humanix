package kpi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/crypto"
)

func isInputErr(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}

func itemByIndicator(ev Evaluation, indicatorID uuid.UUID) (EvaluationItem, bool) {
	for _, it := range ev.Items {
		if it.IndicatorID != nil && *it.IndicatorID == indicatorID {
			return it, true
		}
	}
	return EvaluationItem{}, false
}

// KPI: indikator, penilaian berbobot, validasi, dan HTTP.
func TestKPIDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var orgID, co uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('KPI Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'KPI Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	var adminAcc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,'Admin KPI',$2) RETURNING id`,
		uuid.NewString()+"@kpi.test", hash).Scan(&adminAcc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, adminAcc) })

	var emp1, emp2 uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'admin_hr',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleID); err != nil {
			return err
		}
		for _, a := range []string{"view", "create", "edit", "delete", "approve"} {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'kpi',$3)`, roleID, co, a); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, adminAcc, roleID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'K001','Ani Kinerja','active') RETURNING id`, co).Scan(&emp1); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'K002','Budi Kinerja','active') RETURNING id`, co).Scan(&emp2)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := New(app)
	indA, err := svc.CreateIndicator(ctx, co, adminAcc, IndicatorInput{Code: " TEPAT ", Name: "Ketepatan waktu", Unit: "persen", Weight: 40})
	if err != nil || indA.Code != "TEPAT" || indA.Weight != 40 || !indA.IsActive || indA.Unit != "persen" {
		t.Fatalf("buat indikator A salah: %+v err=%v", indA, err)
	}
	indB, err := svc.CreateIndicator(ctx, co, adminAcc, IndicatorInput{Code: "KUAL", Name: "Kualitas kerja", Weight: 60})
	if err != nil || !indB.IsActive {
		t.Fatalf("buat indikator B salah: %+v err=%v", indB, err)
	}
	indC, err := svc.CreateIndicator(ctx, co, adminAcc, IndicatorInput{Code: "HAPUS", Name: "Sementara", Weight: 10})
	if err != nil {
		t.Fatalf("buat indikator C: %v", err)
	}
	if _, err := svc.CreateIndicator(ctx, co, adminAcc, IndicatorInput{Code: "tepat", Name: "Ganda"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("kode ganda harus ErrConflict, dapat %v", err)
	}
	if _, err := svc.CreateIndicator(ctx, co, adminAcc, IndicatorInput{Code: "X-1", Name: "Bobot salah", Weight: 101}); !isInputErr(err) {
		t.Fatalf("bobot 101 harus InputError, dapat %v", err)
	}
	upd, err := svc.UpdateIndicator(ctx, co, adminAcc, indA.ID, IndicatorInput{Code: "TEPAT", Name: "Ketepatan waktu hadir", Weight: 40, IsActive: boolPtr(true)})
	if err != nil || upd.Name != "Ketepatan waktu hadir" {
		t.Fatalf("ubah indikator salah: %+v err=%v", upd, err)
	}
	if _, err := svc.UpdateIndicator(ctx, co, adminAcc, uuid.New(), IndicatorInput{Code: "Z-1", Name: "Hilang"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ubah indikator tak dikenal harus ErrNotFound, dapat %v", err)
	}

	// Nilai akhir = (90*40 + 80*60) / 100 = 84 → B.
	ev, err := svc.CreateEvaluation(ctx, co, adminAcc, EvaluationInput{
		EmployeeID: &emp1, Period: "2026-Q4", Note: "Evaluasi akhir tahun",
		Items: []EvaluationItemInput{
			{IndicatorID: indA.ID, Score: 90, Note: "rajin"},
			{IndicatorID: indB.ID, Score: 80},
		},
	})
	if err != nil {
		t.Fatalf("buat penilaian: %v", err)
	}
	itA, okA := itemByIndicator(ev, indA.ID)
	itB, okB := itemByIndicator(ev, indB.ID)
	if math.Abs(ev.TotalScore-84) > 0.001 || ev.Grade != "B" || ev.EmployeeName != "Ani Kinerja" || ev.EmployeeNo != "K001" ||
		len(ev.Items) != 2 || !okA || !okB || itA.IndicatorName != "Ketepatan waktu hadir" || itA.Weight != 40 || itA.Score != 90 || itA.Note != "rajin" || itB.Score != 80 {
		t.Fatalf("penilaian salah: %+v", ev)
	}
	if _, err := svc.CreateEvaluation(ctx, co, adminAcc, EvaluationInput{
		EmployeeID: &emp1, Period: "2026-q4", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 70}},
	}); !errors.Is(err, ErrEvalConflict) {
		t.Fatalf("periode ganda harus ErrEvalConflict, dapat %v", err)
	}
	if _, err := svc.CreateEvaluation(ctx, co, adminAcc, EvaluationInput{
		EmployeeID: ptrUUID(uuid.New()), Period: "2026-Q4", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 70}},
	}); !errors.Is(err, ErrEmployeeNotFound) {
		t.Fatalf("karyawan tak dikenal harus ErrEmployeeNotFound, dapat %v", err)
	}

	list, err := svc.ListEvaluations(ctx, co, &emp1, "2026-q4")
	if err != nil || len(list) != 1 || list[0].ID != ev.ID || len(list[0].Items) != 0 {
		t.Fatalf("daftar penilaian salah: %+v err=%v", list, err)
	}
	if list, err := svc.ListEvaluations(ctx, co, &emp2, ""); err != nil || len(list) != 0 {
		t.Fatalf("daftar karyawan tanpa penilaian harus kosong: %+v err=%v", list, err)
	}

	// Ubah: (95*40 + 95*60) / 100 = 95 → A; rincian diganti.
	ev2, err := svc.UpdateEvaluation(ctx, co, adminAcc, ev.ID, EvaluationInput{
		Note: "Revisi",
		Items: []EvaluationItemInput{
			{IndicatorID: indA.ID, Score: 95},
			{IndicatorID: indB.ID, Score: 95, Note: "sangat baik"},
		},
	})
	itB2, okB2 := itemByIndicator(ev2, indB.ID)
	if err != nil || math.Abs(ev2.TotalScore-95) > 0.001 || ev2.Grade != "A" || len(ev2.Items) != 2 || !okB2 || itB2.Note != "sangat baik" || ev2.Note != "Revisi" {
		t.Fatalf("ubah penilaian salah: %+v err=%v", ev2, err)
	}
	if _, err := svc.UpdateEvaluation(ctx, co, adminAcc, uuid.New(), EvaluationInput{Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 80}}}); !errors.Is(err, ErrEvalNotFound) {
		t.Fatalf("ubah penilaian tak dikenal harus ErrEvalNotFound, dapat %v", err)
	}

	// Indikator yang dinonaktifkan tetap boleh dipertahankan saat penilaian lama diubah.
	if _, err := svc.UpdateIndicator(ctx, co, adminAcc, indB.ID, IndicatorInput{Code: "KUAL", Name: "Kualitas kerja", Weight: 60, IsActive: boolPtr(false)}); err != nil {
		t.Fatalf("nonaktifkan indikator B: %v", err)
	}
	ev3, err := svc.UpdateEvaluation(ctx, co, adminAcc, ev.ID, EvaluationInput{
		Note: "Revisi saat indikator nonaktif",
		Items: []EvaluationItemInput{
			{IndicatorID: indA.ID, Score: 96},
			{IndicatorID: indB.ID, Score: 96},
		},
	})
	if err != nil || math.Abs(ev3.TotalScore-96) > 0.001 {
		t.Fatalf("ubah penilaian dengan indikator nonaktif harus berhasil: %+v err=%v", ev3, err)
	}
	if _, err := svc.CreateEvaluation(ctx, co, adminAcc, EvaluationInput{
		EmployeeID: &emp2, Period: "2027-Q1", Items: []EvaluationItemInput{{IndicatorID: indB.ID, Score: 80}},
	}); !isInputErr(err) {
		t.Fatalf("indikator nonaktif pada penilaian baru harus InputError, dapat %v", err)
	}
	if _, err := svc.UpdateIndicator(ctx, co, adminAcc, indB.ID, IndicatorInput{Code: "KUAL", Name: "Kualitas kerja", Weight: 60, IsActive: boolPtr(true)}); err != nil {
		t.Fatalf("aktifkan lagi indikator B: %v", err)
	}

	// Validasi rincian.
	bad := []EvaluationInput{
		{EmployeeID: &emp2, Period: "2026-Q4", Items: nil},
		{EmployeeID: &emp2, Period: "2026-Q4", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 80}, {IndicatorID: indA.ID, Score: 90}}},
		{EmployeeID: &emp2, Period: "2026-Q4", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 101}}},
		{EmployeeID: &emp2, Period: "", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 80}}},
		{EmployeeID: &emp2, Period: "2026 Q4", Items: []EvaluationItemInput{{IndicatorID: indA.ID, Score: 80}}},
		{EmployeeID: &emp2, Period: "2026-Q4", Items: []EvaluationItemInput{{IndicatorID: uuid.New(), Score: 80}}},
	}
	for i, in := range bad {
		if _, err := svc.CreateEvaluation(ctx, co, adminAcc, in); !isInputErr(err) {
			t.Errorf("validasi %d harus InputError, dapat %v", i, err)
		}
	}
	if _, err := svc.UpdateIndicator(ctx, co, adminAcc, indC.ID, IndicatorInput{Code: "HAPUS", Name: "Sementara", Weight: 10, IsActive: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateEvaluation(ctx, co, adminAcc, EvaluationInput{
		EmployeeID: &emp2, Period: "2026-Q4", Items: []EvaluationItemInput{{IndicatorID: indC.ID, Score: 80}},
	}); !isInputErr(err) {
		t.Fatalf("indikator nonaktif harus InputError, dapat %v", err)
	}

	// Indikator yang dipakai penilaian tidak bisa dihapus; setelah penilaian dihapus, bisa.
	if err := svc.DeleteIndicator(ctx, co, adminAcc, indA.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("hapus indikator terpakai harus ErrInUse, dapat %v", err)
	}
	if err := svc.DeleteEvaluation(ctx, co, adminAcc, ev.ID); err != nil {
		t.Fatalf("hapus penilaian: %v", err)
	}
	if err := svc.DeleteEvaluation(ctx, co, adminAcc, ev.ID); !errors.Is(err, ErrEvalNotFound) {
		t.Fatalf("hapus penilaian kedua harus ErrEvalNotFound, dapat %v", err)
	}
	if err := svc.DeleteIndicator(ctx, co, adminAcc, indC.ID); err != nil {
		t.Fatalf("hapus indikator bebas: %v", err)
	}
	if err := svc.DeleteIndicator(ctx, co, adminAcc, indA.ID); err != nil {
		t.Fatalf("hapus indikator setelah penilaian dihapus: %v", err)
	}

	testTargets(ctx, t, svc, app, co, adminAcc, emp1, emp2)

	// HTTP.
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	router := chi.NewRouter()
	NewHandler(svc, authSvc, employee.New(app)).Routes(router)
	var email string
	if err := owner.QueryRow(ctx, `SELECT email FROM accounts WHERE id=$1`, adminAcc).Scan(&email); err != nil {
		t.Fatal(err)
	}
	login, err := authSvc.Login(ctx, email, "Rahasia123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+login.AccessToken)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := call(http.MethodGet, "/api/v1/kpi/indicators", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET indikator = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/v1/kpi/indicators", `{"code":"SIKAP","name":"Sikap kerja","weight":20}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST indikator = %d: %s", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodPost, "/api/v1/kpi/evaluations",
		`{"employee_id":"`+emp2.String()+`","period":"2026-Q4","items":[{"indicator_id":"`+indB.ID.String()+`","score":85,"note":"baik"}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST penilaian = %d: %s", rec.Code, rec.Body.String())
	}
	var mk Evaluation
	if err := json.Unmarshal(rec.Body.Bytes(), &mk); err != nil || mk.Grade != "B" || math.Abs(mk.TotalScore-85) > 0.001 || len(mk.Items) != 1 {
		t.Fatalf("respons penilaian salah: %s err=%v", rec.Body.String(), err)
	}
	if rec := call(http.MethodGet, "/api/v1/kpi/evaluations/"+mk.ID.String(), ""); rec.Code != http.StatusOK {
		t.Fatalf("GET penilaian = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPut, "/api/v1/kpi/evaluations/"+mk.ID.String(),
		`{"note":"revisi","items":[{"indicator_id":"`+indB.ID.String()+`","score":92}]}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT penilaian = %d: %s", rec.Code, rec.Body.String())
	}
	// ESS: belum tertaut = 403; tertaut ke emp1 tidak melihat nilai emp2; tertaut ke emp2 melihat rinciannya.
	mine := func(emp *uuid.UUID) (int, []Evaluation) {
		t.Helper()
		if _, err := owner.Exec(ctx, `UPDATE employees SET account_id=CASE WHEN id=$2 THEN $3::uuid END WHERE company_id=$1`, co, emp, adminAcc); err != nil {
			t.Fatal(err)
		}
		rec := call(http.MethodGet, "/api/mobile/v1/me/kpi", "")
		var res struct{ Items []Evaluation }
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return rec.Code, res.Items
	}
	if code, _ := mine(nil); code != http.StatusForbidden {
		t.Fatalf("akun tanpa karyawan harus 403, dapat %d", code)
	}
	if code, items := mine(&emp1); code != http.StatusOK || len(items) != 0 {
		t.Fatalf("nilai karyawan lain tidak boleh terlihat: %d %+v", code, items)
	}
	if code, items := mine(&emp2); code != http.StatusOK || len(items) != 1 || items[0].ID != mk.ID || len(items[0].Items) != 1 {
		t.Fatalf("KPI saya salah: %d %+v", code, items)
	}
	if rec := call(http.MethodDelete, "/api/v1/kpi/evaluations/"+mk.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE penilaian = %d: %s", rec.Code, rec.Body.String())
	}
}

func boolPtr(b bool) *bool            { return &b }
func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }
