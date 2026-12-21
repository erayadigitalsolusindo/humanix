package ias

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetCompanySignsRequest(t *testing.T) {
	const keyID, secret = "sk_test", "ss_test"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/api/v1/company" {
			t.Errorf("permintaan salah: %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("X-Siak-Key") != keyID {
			t.Errorf("X-Siak-Key = %q", r.Header.Get("X-Siak-Key"))
		}
		ts := r.Header.Get("X-Siak-Timestamp")
		if ts == "" {
			t.Error("X-Siak-Timestamp kosong")
		}
		want := Sign(secret, ts, http.MethodGet, "/api/v1/company", nil)
		if got := r.Header.Get("X-Siak-Signature"); got != want {
			t.Errorf("signature = %q, mau %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"11111111-1111-1111-1111-111111111111","name":"PT Contoh"}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, KeyID: keyID, Secret: secret})
	co, err := c.GetCompany(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if co.Name != "PT Contoh" || co.ID == "" {
		t.Fatalf("company = %+v", co)
	}
}

func TestJournalMoneyWireFormat(t *testing.T) {
	const keyID, secret = "sk_test", "ss_test"
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/journals":
			b := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(b)
			gotBody = string(b)
			want := Sign(secret, r.Header.Get("X-Siak-Timestamp"), http.MethodPost, "/api/v1/journals", b)
			if r.Header.Get("X-Siak-Signature") != want {
				t.Errorf("signature POST salah")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			// Bentuk respons IAS nyata: nominal string desimal rupiah.
			_, _ = w.Write([]byte(`{"id":"j1","status":"draft","date":"2026-12-31","total":"7121387.00","lines":[{"account_code":"6101","debit":"7121387.00","credit":"0.00","memo":"x"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, KeyID: keyID, Secret: secret})
	j, err := c.PostJournal(context.Background(), JournalInput{
		Source: "eraya_hr", Ref: "PAYROLL/2026-12/RUN-001", Date: "2026-12-31",
		Lines: []JournalLine{{AccountCode: "6101", Debit: 712_138_700, Memo: "x"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotBody, `"debit":"7121387.00"`) || !strings.Contains(gotBody, `"credit":"0.00"`) {
		t.Fatalf("payload tidak memakai string rupiah: %s", gotBody)
	}
	if j.Total != 712_138_700 || len(j.Lines) != 1 || j.Lines[0].Debit != 712_138_700 {
		t.Fatalf("respons tidak dikonversi ke sen: %+v", j)
	}
}

func TestParseRupiah(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{`"50000000.00"`, 5_000_000_000},
		{`"1234.5"`, 123_450},
		{`0`, 0},
		{`1234.56`, 123_456},
		{`""`, 0},
	}
	for _, c := range cases {
		got, err := parseRupiah(json.RawMessage(c.raw))
		if err != nil || got != c.want {
			t.Fatalf("parseRupiah(%s) = %d, %v; ingin %d", c.raw, got, err, c.want)
		}
	}
	if _, err := parseRupiah(json.RawMessage(`"1.234"`)); err == nil {
		t.Fatal("lebih dari 2 desimal harus ditolak")
	}
}

func TestGetCompanyErrors(t *testing.T) {
	if _, err := New(Config{}).GetCompany(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("tanpa kredensial harus ErrNotConfigured, dapat %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_credentials"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, KeyID: "sk", Secret: "ss"})
	_, err := c.GetCompany(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("harus APIError 401, dapat %v", err)
	}
}

func TestGetAccounts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/api/v1/accounts" {
			t.Errorf("uri = %s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"accounts":[{"code":"6101","name":"Beban Gaji","class":"expense","is_group":false,"active":true,"currency":"IDR"}]}`))
	}))
	defer srv.Close()
	got, err := New(Config{BaseURL: srv.URL, KeyID: "k", Secret: "s"}).GetAccounts(context.Background())
	if err != nil || len(got) != 1 || got[0].Code != "6101" || !got[0].Active || got[0].IsGroup {
		t.Fatalf("got %+v, err %v", got, err)
	}
}
