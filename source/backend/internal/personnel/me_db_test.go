package personnel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// ESS /me/documents & /me/family: karyawan hanya melihat data miliknya sendiri.
func TestMyDocumentsFamilyDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('ESS Doc Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'ESS Doc Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	newAccount := func() uuid.UUID {
		var id uuid.UUID
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Uji') RETURNING id`, uuid.NewString()+"@essdoc.test").Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, id) })
		return id
	}
	accA, accB, accNone := newAccount(), newAccount(), newAccount()
	var empA, empB uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'D001','A',$2) RETURNING id`, co, accA).Scan(&empA); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'D002','B',$2) RETURNING id`, co, accB).Scan(&empB)
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(app)
	doc := DocumentInput{DocType: "ktp", Title: "KTP", FileName: "ktp.jpg", Content: "data:image/jpeg;base64,AAAA"}
	docA, err := svc.CreateDocument(ctx, co, accA, empA, doc)
	if err != nil {
		t.Fatal(err)
	}
	docB, err := svc.CreateDocument(ctx, co, accA, empB, doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateFamily(ctx, co, accA, empB, FamilyInput{Name: "Anak B", Relation: "child", IsDependent: true}); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(svc, nil, employee.New(app))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			acc := uuid.MustParse(req.Header.Get("X-Test-Account"))
			next.ServeHTTP(w, req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{AccountID: acc, CompanyID: co})))
		})
	})
	r.Get("/me/documents", h.myDocs)
	r.Get("/me/documents/{docID}/content", h.myDocContent)
	r.Get("/me/family", h.myFamily)
	call := func(acc uuid.UUID, path string, out any) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Test-Account", acc.String())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if out != nil && rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code
	}

	var docs struct{ Items []Document }
	if code := call(accA, "/me/documents", &docs); code != 200 || len(docs.Items) != 1 || docs.Items[0].ID != docA.ID {
		t.Fatalf("dokumen A: code=%d items=%+v", code, docs.Items)
	}
	var content struct{ Content string }
	if code := call(accA, "/me/documents/"+docA.ID.String()+"/content", &content); code != 200 || content.Content == "" {
		t.Fatalf("isi dokumen sendiri: code=%d", code)
	}
	if code := call(accA, "/me/documents/"+docB.ID.String()+"/content", nil); code != http.StatusNotFound {
		t.Fatalf("isi dokumen karyawan lain harus 404, dapat %d", code)
	}
	var fam FamilySummary
	if code := call(accA, "/me/family", &fam); code != 200 || len(fam.Items) != 0 {
		t.Fatalf("keluarga A harus kosong: code=%d items=%+v", code, fam.Items)
	}
	if code := call(accB, "/me/family", &fam); code != 200 || len(fam.Items) != 1 || fam.Items[0].Name != "Anak B" {
		t.Fatalf("keluarga B: code=%d items=%+v", code, fam.Items)
	}
	if code := call(accNone, "/me/documents", nil); code != http.StatusForbidden {
		t.Fatalf("akun tanpa karyawan harus 403, dapat %d", code)
	}
}
