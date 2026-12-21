package org

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
)

// Regresi: query shift pernah memuat `'+shiftCols+'` (teks literal, bukan sambungan string).
func TestShiftQueriesDB(t *testing.T) {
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

	var orgID, co, shiftID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Shift Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Shift Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO shifts (company_id, name, start_time, end_time, work_days) VALUES ($1,'Pagi','08:00','12:00','{1,2,3,4,5,6}') RETURNING id`, co).Scan(&shiftID); err != nil {
		t.Fatal(err)
	}

	svc := New(app)
	sh, err := svc.ShiftByID(ctx, co, shiftID)
	if err != nil || sh.Name != "Pagi" || sh.StartTime != "08:00" || sh.EndTime != "12:00" || len(sh.WorkDays) != 6 {
		t.Fatalf("ShiftByID = %+v err=%v", sh, err)
	}
	list, err := svc.ListShifts(ctx, co)
	if err != nil || len(list) != 1 || list[0].ID != shiftID {
		t.Fatalf("ListShifts = %+v err=%v", list, err)
	}
}
