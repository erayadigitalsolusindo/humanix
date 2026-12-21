package attendance

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
)

// Ikat satu perangkat per karyawan: presensi pertama mengikat, perangkat lain ditolak,
// HR bisa mereset, dan daftar wajah untuk layar HR hanya berisi metadata (diuji ke PostgreSQL sungguhan).
func TestDeviceBindingDB(t *testing.T) {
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

	var orgID, co, acc, empID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Device Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Device Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun Perangkat') RETURNING id`, uuid.NewString()+"@dev.test").Scan(&acc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'DEV1','Karyawan Uji',$2) RETURNING id`, co, acc).Scan(&empID)
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(app, org.New(app), employee.New(app))
	empSvc := employee.New(app)
	svc.SetFaceKey([]byte("0123456789abcdef0123456789abcdef"))
	punch := PunchInput{Latitude: -7.05, Longitude: 110.43, Selfie: "data:image/jpeg;base64,AA=="}
	ctxA := auth.WithDeviceID(ctx, "device-aaa")
	ctxB := auth.WithDeviceID(ctx, "device-bbb")

	// Presensi pertama dari perangkat A mengikat karyawan ke perangkat itu.
	if _, err := svc.CheckIn(ctxA, co, acc, punch); err != nil {
		t.Fatalf("check-in perangkat A: %v", err)
	}
	emp, err := empSvc.Get(ctx, co, empID)
	if err != nil || emp.DeviceBoundAt == nil {
		t.Fatalf("perangkat harus terikat setelah presensi pertama: %+v err=%v", emp, err)
	}

	// Perangkat lain ditolak untuk presensi pulang, ping lokasi, dan daftar wajah.
	if _, err := svc.CheckOut(ctxB, co, acc, punch); !errors.Is(err, ErrDeviceMismatch) {
		t.Fatalf("check-out perangkat B harus HR-ATT-013, dapat %v", err)
	}
	if err := svc.RecordLocation(ctxB, co, acc, LocationInput{Latitude: -7.05, Longitude: 110.43}); !errors.Is(err, ErrDeviceMismatch) {
		t.Fatalf("ping perangkat B harus ditolak, dapat %v", err)
	}
	emb := make([]float32, FaceDim)
	emb[0] = 1
	if err := svc.EnrollFace(ctxB, co, acc, FaceEnrollInput{Embedding: emb, Consent: true}); !errors.Is(err, ErrDeviceMismatch) {
		t.Fatalf("daftar wajah perangkat B harus ditolak, dapat %v", err)
	}

	// Perangkat terikat: daftar wajah tersimpan, terlihat di daftar HR, lalu bisa dihapus HR.
	if err := svc.EnrollFace(ctxA, co, acc, FaceEnrollInput{Embedding: emb, Consent: true}); err != nil {
		t.Fatalf("daftar wajah perangkat A: %v", err)
	}
	faces, err := svc.ListFaces(ctx, co)
	if err != nil || len(faces) != 1 || faces[0].EmployeeID != empID {
		t.Fatalf("daftar wajah HR salah: %+v err=%v", faces, err)
	}
	if err := svc.DeleteFace(ctx, co, acc, empID); err != nil {
		t.Fatalf("hapus wajah oleh HR: %v", err)
	}
	if faces, err = svc.ListFaces(ctx, co); err != nil || len(faces) != 0 {
		t.Fatalf("wajah harus terhapus: %+v err=%v", faces, err)
	}
	if _, err := svc.CheckOut(ctxA, co, acc, punch); err != nil {
		t.Fatalf("check-out perangkat terikat: %v", err)
	}

	// HR mereset ikatan perangkat.
	if err := empSvc.ResetDevice(ctx, co, acc, empID); err != nil {
		t.Fatalf("reset perangkat: %v", err)
	}
	if emp, err = empSvc.Get(ctx, co, empID); err != nil || emp.DeviceBoundAt != nil {
		t.Fatalf("ikatan perangkat harus lepas: %+v err=%v", emp, err)
	}
}
