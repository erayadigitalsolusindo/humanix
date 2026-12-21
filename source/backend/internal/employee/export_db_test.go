package employee

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/table"
)

// HR-EMP-11: ekspor karyawan ke Excel bisa diimpor ulang; galat dilaporkan per baris saat pratinjau.
func TestExportImportXLSXDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Ekspor Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Ekspor Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO employees (company_id, employee_no, name, npwp, status, join_date) VALUES ($1,'E001','Budi','012345678901234','active','2026-01-05')`, co)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := New(app)
	rows, err := svc.ExportRows(ctx, co, "")
	if err != nil || len(rows) != 1 || rows[0][0] != "E001" || rows[0][11] != "012345678901234" {
		t.Fatalf("ekspor: %v %v", rows, err)
	}
	// Ubah nomor agar baris 2 valid, baris 3 tanpa nama (galat), baris 4 kosong (diabaikan).
	rows[0][0], rows[0][11] = "E002", ""
	data, err := table.XLSX(ExportColumns, append(rows, []string{"E003"}, []string{}))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := svc.ImportXLSX(ctx, co, uuid.Nil, data, true)
	if err != nil || rep.Total != 2 || rep.Valid != 1 || len(rep.Errors) != 1 || rep.Errors[0].Row != 3 {
		t.Fatalf("pratinjau impor: %+v %v", rep, err)
	}
	if _, err := svc.ImportXLSX(ctx, co, uuid.Nil, []byte("bukan excel"), true); err == nil {
		t.Fatal("berkas rusak harus ditolak")
	}
}
