package attendance

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/crypto"
)

// Kunjungan klien live tracking: mulai/akhiri, isolasi milik sendiri, endpoint /me, dan akses rute.
func TestClientVisitsDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Visit Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Visit Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}

	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	newAccount := func(name string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,$2,$3) RETURNING id`,
			uuid.NewString()+"@visit.test", name, hash).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, id) })
		return id
	}
	accA, accB, accMgr := newAccount("Karyawan A"), newAccount("Karyawan B"), newAccount("Manajer")

	// Peran: employee (attendance:view + create) dan manager (tambah attendance:approve).
	var roleEmp, roleMgr uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'employee',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleEmp); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'manager',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleMgr); err != nil {
			return err
		}
		for _, p := range [][2]string{{"attendance", "view"}, {"attendance", "create"}} {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,$3,$4)`, roleEmp, co, p[0], p[1]); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,$3,$4)`, roleMgr, co, p[0], p[1]); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'attendance','approve'), ($1,$2,'tracking','approve')`, roleMgr, co); err != nil {
			return err
		}
		for acc, role := range map[uuid.UUID]uuid.UUID{accA: roleEmp, accB: roleEmp, accMgr: roleMgr} {
			if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, acc, role); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed peran: %v", err)
	}

	var clientID uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'V001','Karyawan A',$2)`, co, accA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'V002','Karyawan B',$2)`, co, accB); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO clients (company_id, name) VALUES ($1,'Klinik Uji') RETURNING id`, co).Scan(&clientID)
	}); err != nil {
		t.Fatalf("seed karyawan/klien: %v", err)
	}

	svc := New(app, org.New(app), employee.New(app))
	ctxA := auth.WithDeviceID(ctx, "visit-device-a")
	ctxB := auth.WithDeviceID(ctx, "visit-device-b")

	sess, err := svc.StartTrackingSession(ctxA, co, accA)
	if err != nil {
		t.Fatalf("mulai sesi: %v", err)
	}
	lat, lng := -7.05, 110.43
	visit, err := svc.StartVisit(ctxA, co, accA, VisitInput{ClientID: &clientID, Latitude: &lat, Longitude: &lng, Notes: "  survei lokasi  "})
	if err != nil {
		t.Fatalf("mulai kunjungan: %v", err)
	}
	if visit.ClientName != "Klinik Uji" || visit.SessionID == nil || *visit.SessionID != sess.ID || visit.Notes != "survei lokasi" {
		t.Fatalf("data kunjungan salah: %+v", visit)
	}
	if _, err := svc.StartVisit(ctxA, co, accA, VisitInput{ClientID: &clientID}); !errors.Is(err, ErrVisitOpen) {
		t.Fatalf("kunjungan kedua harus ErrVisitOpen, dapat %v", err)
	}
	if _, err := svc.StartVisit(ctxB, co, accB, VisitInput{ClientID: &clientID, SessionID: &sess.ID}); !errors.Is(err, ErrNoTrackingSession) {
		t.Fatalf("sesi milik karyawan lain harus ErrNoTrackingSession, dapat %v", err)
	}

	// Daftar kunjungan sendiri: karyawan B tidak melihat kunjungan karyawan A.
	mine, err := svc.MyVisits(ctxA, co, accA, &sess.ID)
	if err != nil || len(mine) != 1 || mine[0].ID != visit.ID || mine[0].ClientName != "Klinik Uji" {
		t.Fatalf("kunjungan sendiri salah: %+v err=%v", mine, err)
	}
	if other, err := svc.MyVisits(ctxB, co, accB, &sess.ID); err != nil || len(other) != 0 {
		t.Fatalf("karyawan B harus melihat 0 kunjungan, dapat %+v err=%v", other, err)
	}
	if _, err := svc.EndVisit(ctxB, co, accB, visit.ID, VisitEndInput{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("akhiri kunjungan milik orang lain harus ErrNotFound, dapat %v", err)
	}
	closed, err := svc.EndVisit(ctxA, co, accA, visit.ID, VisitEndInput{})
	if err != nil || closed.LeftAt == nil || closed.DurationMin == nil {
		t.Fatalf("akhiri kunjungan: %+v err=%v", closed, err)
	}

	// Kunjungan offline: id + arrived_at/left_at dari klien; pengiriman ulang idempoten.
	offlineID := uuid.New()
	arrived := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Second)
	left := arrived.Add(20 * time.Minute)
	offlineIn := VisitInput{ID: &offlineID, ClientID: &clientID, ArrivedAt: &arrived, Notes: "offline"}
	first, err := svc.StartVisit(ctxA, co, accA, offlineIn)
	if err != nil || first.ID != offlineID || !first.ArrivedAt.Equal(arrived) || first.Notes != "offline" {
		t.Fatalf("kunjungan offline: %+v err=%v", first, err)
	}
	again, err := svc.StartVisit(ctxA, co, accA, offlineIn)
	if err != nil || again.ID != offlineID || !again.ArrivedAt.Equal(arrived) {
		t.Fatalf("kirim ulang kunjungan offline harus idempoten: %+v err=%v", again, err)
	}
	ended, err := svc.EndVisit(ctxA, co, accA, offlineID, VisitEndInput{LeftAt: &left})
	if err != nil || ended.LeftAt == nil || !ended.LeftAt.Equal(left) || ended.DurationMin == nil || *ended.DurationMin != 20 {
		t.Fatalf("akhiri kunjungan offline: %+v err=%v", ended, err)
	}
	reEnded, err := svc.EndVisit(ctxA, co, accA, offlineID, VisitEndInput{LeftAt: &left})
	if err != nil || reEnded.DurationMin == nil || *reEnded.DurationMin != 20 {
		t.Fatalf("kirim ulang akhir kunjungan harus idempoten: %+v err=%v", reEnded, err)
	}

	// Endpoint HTTP: /me/tracking/visits milik sendiri; rute sesi hanya untuk attendance:approve.
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	router := chi.NewRouter()
	NewHandler(svc, authSvc).Routes(router)

	call := func(method, path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	empLogin, err := authSvc.Login(ctx, accountEmail(t, owner, accA), "Rahasia123!")
	if err != nil {
		t.Fatalf("login karyawan: %v", err)
	}
	mgrLogin, err := authSvc.Login(ctx, accountEmail(t, owner, accMgr), "Rahasia123!")
	if err != nil {
		t.Fatalf("login manajer: %v", err)
	}

	rec := call(http.MethodGet, "/api/mobile/v1/me/tracking/visits?session_id="+sess.ID.String(), empLogin.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET kunjungan sendiri = %d: %s", rec.Code, rec.Body.String())
	}
	var visitsResp struct {
		Items []ClientVisit `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &visitsResp); err != nil {
		t.Fatalf("respons kunjungan sendiri salah: %s err=%v", rec.Body.String(), err)
	}
	foundVisit, foundOffline := false, false
	for _, it := range visitsResp.Items {
		foundVisit = foundVisit || it.ID == visit.ID
		foundOffline = foundOffline || it.ID == offlineID
	}
	if len(visitsResp.Items) != 2 || !foundVisit || !foundOffline {
		t.Fatalf("respons kunjungan sendiri salah: %s", rec.Body.String())
	}

	routePath := "/api/v1/tracking/sessions/" + sess.ID.String() + "/route"
	if rec := call(http.MethodGet, routePath, empLogin.AccessToken); rec.Code != http.StatusForbidden {
		t.Fatalf("rute sesi oleh karyawan harus 403, dapat %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodGet, routePath, mgrLogin.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("rute sesi oleh manajer harus 200, dapat %d: %s", rec.Code, rec.Body.String())
	}

	// Pembersihan harian: hanya titik lebih dari 90 hari yang dihapus.
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO tracking_points (company_id, session_id, employee_id, latitude, longitude, recorded_at)
			SELECT company_id, id, employee_id, -7, 110, now() - d * interval '1 day' FROM tracking_sessions, unnest(ARRAY[89, 91]) d WHERE id=$1`, sess.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.PurgeTrackingPoints(ctx, co); err != nil || n != 1 {
		t.Fatalf("pembersihan titik lama: %d err=%v", n, err)
	}
}

func accountEmail(t *testing.T, owner *pgxpool.Pool, accID uuid.UUID) string {
	t.Helper()
	var email string
	if err := owner.QueryRow(context.Background(), `SELECT email FROM accounts WHERE id=$1`, accID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	return email
}
