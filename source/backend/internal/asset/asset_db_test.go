package asset

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

// Inventaris aset: CRUD, serah terima/kembali, riwayat, dan akses HTTP.
func TestAssetsDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Asset Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Asset Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}

	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	var adminAcc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,'Admin Aset',$2) RETURNING id`,
		uuid.NewString()+"@asset.test", hash).Scan(&adminAcc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, adminAcc) })

	var empID uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'admin_hr',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleID); err != nil {
			return err
		}
		for _, a := range []string{"view", "create", "edit", "delete", "approve"} {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'assets',$3)`, roleID, co, a); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, adminAcc, roleID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'A001','Pemegang Aset','active') RETURNING id`, co).Scan(&empID)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := New(app)
	created, err := svc.Create(ctx, co, adminAcc, Input{
		Code: "LP-001", Name: " Laptop Lenovo ", Category: "laptop", SerialNo: "SN123", PurchaseDate: "2026-01-15", PurchasePrice: 12000000, Condition: "good",
	})
	if err != nil {
		t.Fatalf("buat aset: %v", err)
	}
	if created.Code != "LP-001" || created.Name != "Laptop Lenovo" || created.PurchasePrice != 12000000 || created.EmployeeID != nil {
		t.Fatalf("data aset salah: %+v", created)
	}
	if _, err := svc.Create(ctx, co, adminAcc, Input{Code: "lp-001", Name: "Duplikat"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("kode ganda harus ErrConflict, dapat %v", err)
	}
	if _, err := svc.Create(ctx, co, adminAcc, Input{Code: "X-1", Name: "Kategori salah", Category: "pesawat"}); err == nil {
		t.Fatal("kategori tidak dikenal harus ditolak")
	}

	items, err := svc.List(ctx, co, nil, "laptop", "available", "lenovo")
	if err != nil || len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("daftar aset salah: %+v err=%v", items, err)
	}

	assigned, err := svc.Assign(ctx, co, adminAcc, created.ID, AssignInput{EmployeeID: &empID, Note: "kebutuhan dinas"})
	if err != nil || assigned.EmployeeID == nil || *assigned.EmployeeID != empID || assigned.AssignedAt == nil || assigned.EmployeeName == nil || *assigned.EmployeeName != "Pemegang Aset" {
		t.Fatalf("serah terima salah: %+v err=%v", assigned, err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, created.ID, AssignInput{EmployeeID: &empID}); !errors.Is(err, ErrAssigned) {
		t.Fatalf("aset yang masih dipegang harus ErrAssigned, dapat %v", err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, created.ID, AssignInput{EmployeeID: ptr(uuid.New())}); !errors.Is(err, ErrAssigned) {
		t.Fatalf("masih harus ErrAssigned sebelum kembali, dapat %v", err)
	}
	if err := svc.Delete(ctx, co, adminAcc, created.ID); !errors.Is(err, ErrAssigned) {
		t.Fatalf("hapus aset yang dipegang harus ErrAssigned, dapat %v", err)
	}

	returned, err := svc.Return(ctx, co, adminAcc, created.ID, ReturnInput{})
	if err != nil || returned.EmployeeID != nil || returned.AssignedAt != nil {
		t.Fatalf("kembalikan aset salah: %+v err=%v", returned, err)
	}
	if _, err := svc.Return(ctx, co, adminAcc, created.ID, ReturnInput{}); !errors.Is(err, ErrNotAssigned) {
		t.Fatalf("kembalikan kedua harus ErrNotAssigned, dapat %v", err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, created.ID, AssignInput{EmployeeID: ptr(uuid.New())}); !errors.Is(err, ErrEmployeeNotFound) {
		t.Fatalf("karyawan tak dikenal harus ErrEmployeeNotFound, dapat %v", err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, created.ID, AssignInput{EmployeeID: &empID}); err != nil {
		t.Fatalf("serah terima ulang: %v", err)
	}
	hist, err := svc.Assignments(ctx, co, &created.ID, &empID)
	if err != nil || len(hist) != 2 || hist[0].ReturnedAt != nil || hist[1].ReturnedAt == nil || hist[0].Note != "" || hist[1].Note != "kebutuhan dinas" {
		t.Fatalf("riwayat serah terima salah: %+v err=%v", hist, err)
	}

	if _, err := svc.Update(ctx, co, adminAcc, created.ID, Input{Code: "LP-002", Name: "Laptop BO", Category: "laptop", Condition: "fair"}); err != nil {
		t.Fatalf("ubah aset: %v", err)
	}
	if _, err := svc.Return(ctx, co, adminAcc, created.ID, ReturnInput{}); err != nil {
		t.Fatalf("kembalikan sebelum hapus: %v", err)
	}
	if err := svc.Delete(ctx, co, adminAcc, created.ID); err != nil {
		t.Fatalf("hapus aset: %v", err)
	}
	if _, err := svc.List(ctx, co, nil, "", "", "LP-002"); err != nil {
		t.Fatal(err)
	}

	// Status, pengembalian berkondisi, dan perawatan (migrasi 0070).
	full, err := svc.Create(ctx, co, adminAcc, Input{Code: "MT-001", Name: "Motor", Category: "kendaraan", PurchasePrice: 24000000, Status: "repair", Location: "Garasi", WarrantyUntil: "2027-01-01", UsefulLifeMonths: 48})
	if err != nil || full.Status != "repair" || full.Location != "Garasi" || full.WarrantyUntil == nil || full.BookValue != 24000000 {
		t.Fatalf("aset lengkap salah: %+v err=%v", full, err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, full.ID, AssignInput{EmployeeID: &empID}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("aset diperbaiki harus ErrUnavailable, dapat %v", err)
	}
	in := Input{Code: "MT-001", Name: "Motor", Category: "kendaraan", Status: "active"}
	if _, err := svc.Update(ctx, co, adminAcc, full.ID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, full.ID, AssignInput{EmployeeID: &empID}); err != nil {
		t.Fatal(err)
	}
	in.Status = "disposed"
	if _, err := svc.Update(ctx, co, adminAcc, full.ID, in); !errors.Is(err, ErrAssigned) {
		t.Fatalf("melepas aset yang dipegang harus ErrAssigned, dapat %v", err)
	}
	if back, err := svc.Return(ctx, co, adminAcc, full.ID, ReturnInput{Condition: "damaged", Note: "spion patah"}); err != nil || back.Condition != "damaged" || back.Status != "active" {
		t.Fatalf("kembali dengan kondisi salah: %+v err=%v", back, err)
	}
	if h, err := svc.Assignments(ctx, co, &full.ID, nil); err != nil || len(h) != 1 || h[0].ReturnCondition != "damaged" || h[0].ReturnNote != "spion patah" {
		t.Fatalf("riwayat kembali salah: %+v err=%v", h, err)
	}
	var ie *InputError
	if _, err := svc.AddMaintenance(ctx, co, adminAcc, full.ID, MaintenanceInput{ServiceDate: "2026-12-01", Description: "Oli", NextServiceDate: "2026-11-01"}); !errors.As(err, &ie) {
		t.Fatalf("servis berikutnya mundur harus ditolak, dapat %v", err)
	}
	if _, err := svc.AddMaintenance(ctx, co, adminAcc, uuid.New(), MaintenanceInput{ServiceDate: "2026-12-01", Description: "Oli"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("aset tak dikenal harus ErrNotFound, dapat %v", err)
	}
	if _, err := svc.AddMaintenance(ctx, co, adminAcc, full.ID, MaintenanceInput{ServiceDate: "2026-06-01", Description: "Oli", Cost: 100000, NextServiceDate: "2026-09-01"}); err != nil {
		t.Fatal(err)
	}
	m, err := svc.AddMaintenance(ctx, co, adminAcc, full.ID, MaintenanceInput{ServiceDate: "2026-12-01", Description: "Ban", Cost: 250000, NextServiceDate: "2027-03-01"})
	if err != nil {
		t.Fatal(err)
	}
	if l, err := svc.List(ctx, co, nil, "", "", "MT-001"); err != nil || len(l) != 1 || l[0].MaintenanceCost != 350000 || l[0].NextServiceDate == nil || *l[0].NextServiceDate != "2027-03-01" {
		t.Fatalf("ringkasan perawatan salah: %+v err=%v", l, err)
	}
	if err := svc.DeleteMaintenance(ctx, co, adminAcc, full.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if l, err := svc.Maintenances(ctx, co, full.ID); err != nil || len(l) != 1 {
		t.Fatalf("riwayat perawatan salah: %+v err=%v", l, err)
	}

	// Serah terima bersamaan: hanya satu yang boleh berhasil, riwayat terbuka tetap satu.
	raceAsset, err := svc.Create(ctx, co, adminAcc, Input{Code: "RC-001", Name: "Aset Balapan", Category: "elektronik"})
	if err != nil {
		t.Fatalf("buat aset balapan: %v", err)
	}
	const n = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	assignOK, assignConflict := 0, 0
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Assign(ctx, co, adminAcc, raceAsset.ID, AssignInput{EmployeeID: &empID})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				assignOK++
			case errors.Is(err, ErrAssigned):
				assignConflict++
			default:
				t.Errorf("assign bersamaan: %v", err)
			}
		}()
	}
	wg.Wait()
	if assignOK != 1 || assignConflict != n-1 {
		t.Fatalf("assign bersamaan: ok=%d conflict=%d", assignOK, assignConflict)
	}
	if hist, err := svc.Assignments(ctx, co, &raceAsset.ID, nil); err != nil || len(hist) != 1 || hist[0].ReturnedAt != nil {
		t.Fatalf("riwayat terbuka setelah assign bersamaan salah: %+v err=%v", hist, err)
	}
	returnOK, returnConflict := 0, 0
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Return(ctx, co, adminAcc, raceAsset.ID, ReturnInput{})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				returnOK++
			case errors.Is(err, ErrNotAssigned):
				returnConflict++
			default:
				t.Errorf("return bersamaan: %v", err)
			}
		}()
	}
	wg.Wait()
	if returnOK != 1 || returnConflict != n-1 {
		t.Fatalf("return bersamaan: ok=%d conflict=%d", returnOK, returnConflict)
	}
	if _, err := svc.Create(ctx, co, adminAcc, Input{Code: "RC-002", Name: "Karyawan Nonaktif"}); err != nil {
		t.Fatalf("buat aset uji nonaktif: %v", err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET status='inactive' WHERE company_id=$1 AND id=$2`, co, empID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Assign(ctx, co, adminAcc, raceAsset.ID, AssignInput{EmployeeID: &empID}); !errors.Is(err, ErrEmployeeNotFound) {
		t.Fatalf("karyawan nonaktif harus ErrEmployeeNotFound, dapat %v", err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET status='active' WHERE company_id=$1 AND id=$2`, co, empID)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// HTTP: daftar dan buat dengan token admin (employees:create).
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	router := chi.NewRouter()
	NewHandler(svc, authSvc).Routes(router)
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
	if rec := call(http.MethodGet, "/api/v1/assets", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET aset = %d: %s", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodPost, "/api/v1/assets", `{"code":"MJ-001","name":"Meja Kerja","category":"perlengkapan","purchase_price":750000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST aset = %d: %s", rec.Code, rec.Body.String())
	}
	var mk Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &mk); err != nil || mk.Code != "MJ-001" {
		t.Fatalf("respons buat aset salah: %s err=%v", rec.Body.String(), err)
	}
	if rec := call(http.MethodPost, "/api/v1/assets/"+mk.ID.String()+"/assign", `{"employee_id":"`+empID.String()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST assign = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/v1/assets/"+mk.ID.String()+"/return", ""); rec.Code != http.StatusOK {
		t.Fatalf("POST return = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodDelete, "/api/v1/assets/"+mk.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE aset = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBookValue(t *testing.T) {
	d := "2025-01-15"
	at := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	for _, c := range []struct {
		life int
		now  string
		want int64
	}{{0, "2026-01-15", 1200}, {12, "2025-02-14", 1200}, {12, "2025-02-15", 1100}, {12, "2025-07-20", 600}, {12, "2030-01-01", 0}, {12, "2024-01-01", 1200}} {
		if got := bookValue(1200, &d, c.life, at(c.now)); got != c.want {
			t.Errorf("umur %d per %s = %d, mau %d", c.life, c.now, got, c.want)
		}
	}
	if bookValue(1200, nil, 12, at("2026-01-01")) != 1200 {
		t.Error("tanpa tanggal beli = harga beli")
	}
}

func ptr(id uuid.UUID) *uuid.UUID { return &id }
