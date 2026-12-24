package ias_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
	"eraya-hr/backend/internal/integration/ias"
)

// Perusahaan ditambah sekali di HR, lalu dibuat atau ditautkan di IAS.
func TestCompanyDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Migrate(ctx, ownerDSN))
	owner, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	must(err)
	defer app.Close()

	const hrSecret = "rahasia-hr-minimal-32-karakter-ya"
	type sent struct {
		CompanyID string   `json:"company_id"`
		Siblings  []string `json:"siblings"`
		Owner     struct{ Email string }
		Company   struct {
			Name, Code string
			IsPKP      bool `json:"is_pkp"`
		}
	}
	var got []sent
	down := true
	newID, oldID := uuid.NewString(), uuid.NewString()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		secret := map[string]string{"hr": hrSecret, "sk_baru": "ss_baru", "sk_lama": "ss_lama"}[r.Header.Get("X-Siak-Key")]
		if ias.Sign(secret, r.Header.Get("X-Siak-Timestamp"), r.Method, r.URL.RequestURI(), body) != r.Header.Get("X-Siak-Signature") {
			http.Error(w, `{"error":"invalid_credentials"}`, 401)
			return
		}
		if down {
			http.Error(w, `{"error":"server_error"}`, 503)
			return
		}
		if r.URL.Path == "/api/v1/company" {
			fmt.Fprintf(w, `{"id":%q,"name":"x"}`, map[string]string{"sk_baru": newID, "sk_lama": oldID}[r.Header.Get("X-Siak-Key")])
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/v1/hr/companies/") {
			w.WriteHeader(204)
			return
		}
		var in sent
		_ = json.Unmarshal(body, &in)
		got = append(got, in)
		if in.CompanyID == "" {
			fmt.Fprintf(w, `{"id":%q,"code":"BR","npwp":null,"key_id":"sk_baru","secret":"ss_baru"}`, newID)
			return
		}
		fmt.Fprintf(w, `{"id":%q,"code":"RSUB2","npwp":"012345678901000"}`, in.CompanyID)
	}))
	defer srv.Close()

	key := []byte("0123456789abcdef0123456789abcdef")
	// Kredensial environment menunjuk satu perusahaan; perusahaan baru tidak boleh ikut memakainya.
	store := ias.NewStore(app, key, ias.Config{BaseURL: srv.URL, KeyID: "sk_lama", Secret: "ss_lama"})
	syncer := ias.NewSyncer(app, store, "https://hr.test")
	dir, authSvc := directory.New(app), auth.New(app, key, time.Hour, 24*time.Hour)
	authSvc.SetIASPush(syncer.Run)
	router := chi.NewRouter()
	directory.NewHandler(dir, authSvc).Routes(router)

	const pass = "Rahasia123!"
	sfx := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + sfx + "@co.test" }
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE email LIKE $1`, "%-"+sfx+"@co.test") //nolint:errcheck
	first, err := dir.Bootstrap(ctx, directory.BootstrapInput{Email: mail("bos"), Name: "Bos", Password: pass, Company: "Lama"})
	must(err)
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, first.OrganizationID) //nolint:errcheck
	var boss uuid.UUID
	must(owner.QueryRow(ctx, `UPDATE accounts SET email_verified_at = now() WHERE email = $1 RETURNING id`, mail("bos")).Scan(&boss))
	_, err = dir.CreateMember(ctx, first.ID, boss, directory.MemberInput{Email: mail("staf"), Name: "Staf", Password: pass, Role: "admin_hr"})
	must(err)

	call := func(who, method, path, body string, want int) (out map[string]any) {
		t.Helper()
		p, err := authSvc.LoginChannel(ctx, mail(who), pass, "", auth.ChannelWeb)
		must(err)
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+p.AccessToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s, mau %d", method, path, w.Code, w.Body, want)
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return
	}
	const setup = `"ias":{"is_pkp":true,"fiscal_year_start_month":4,"company_type":"single"}`
	baru := `{"name":"PT Baru","npwp":"012345678901001",` + setup + `}`

	call("bos", "POST", "/api/v1/companies", baru, 503) // server belum dihubungkan
	syncer.EnableCompanies(srv.URL, hrSecret)
	dir.SetIASCompanies(syncer.CompaniesEnabled())
	call("staf", "POST", "/api/v1/companies", baru, 403)
	call("staf", "PUT", "/api/v1/companies/"+first.ID.String(), `{"name":"Dibajak"}`, 403)
	call("bos", "POST", "/api/v1/companies", `{"name":"X","code":"ini terlalu panjang","npwp":"1"}`, 400)
	call("bos", "POST", "/api/v1/companies", `{"name":"X",`+setup+`}`, 400) // PKP tanpa NPWP

	// IAS mati: tersimpan di HR dan menunggu, lalu worker menyelesaikannya.
	co := call("bos", "POST", "/api/v1/companies", baru, 201)
	if co["ias_sync_pending"] != true || co["ias_linked"] != false || co["ias_sync_error"] == nil {
		t.Fatalf("IAS mati: %v", co)
	}
	id := uuid.MustParse(co["id"].(string))
	if c, err := store.ClientFor(ctx, id); err != nil || c.Configured() {
		t.Fatalf("perusahaan baru memakai kredensial environment: %v", err)
	}
	down = false
	syncer.Run(ctx, id, uuid.Nil)
	syncer.Run(ctx, id, uuid.Nil)
	if len(got) != 1 || got[0].CompanyID != "" || !got[0].Company.IsPKP || got[0].Owner.Email != mail("bos") {
		t.Fatalf("terkirim: %+v", got)
	}
	m, err := dir.Member(ctx, id, boss)
	must(err)
	if !slices.Equal(m.Apps, []string{"hr", "ias"}) || m.IASRole != "owner" || m.IASSyncPending {
		t.Fatalf("pemilik: %+v", m)
	}

	// Ubah di HR ikut ke IAS lewat kunci yang diterbitkan; kode yang kosong tadi terisi dari IAS.
	uri := "/api/v1/companies/" + id.String()
	co = call("bos", "PUT", uri, `{"name":"PT Baru Sekali","code":"pbs"}`, 200)
	if co["code"] != "PBS" || co["ias_linked"] != true || co["ias_sync_pending"] != false || co["ias_sync_error"] != nil {
		t.Fatalf("ubah: %v", co)
	}
	if x := got[len(got)-1]; x.CompanyID != newID || x.Company.Name != "PT Baru Sekali" || x.Company.IsPKP {
		t.Fatalf("ubah terkirim: %+v", x)
	}

	// Perusahaan lama yang sudah punya kunci API: ditautkan, kode dan NPWP dari IAS dipakai.
	_, err = store.Save(ctx, first.ID, boss, ias.CredentialInput{BaseURL: srv.URL, KeyID: "sk_lama", Secret: "ss_lama"})
	must(err)
	co = call("bos", "PUT", "/api/v1/companies/"+first.ID.String(), `{"name":"Lama","ias":{"fiscal_year_start_month":1,"company_type":"single"}}`, 200)
	if co["code"] != "RSUB2" || co["npwp"] != "012345678901000" || co["ias_linked"] != true || co["ias_sync_pending"] != false {
		t.Fatalf("taut: %v", co)
	}
	if x := got[len(got)-1]; x.CompanyID != oldID || !slices.Equal(x.Siblings, []string{id.String()}) {
		t.Fatalf("taut terkirim: %+v", x)
	}

	// Kredensial dihapus = putus; perubahan berikutnya tidak dikirim.
	_, err = store.Delete(ctx, id, boss)
	must(err)
	n := len(got)
	if co = call("bos", "PUT", uri, `{"name":"PT Putus","code":"PBS"}`, 200); co["ias_linked"] != false || len(got) != n {
		t.Fatalf("putus: %v", co)
	}
}
