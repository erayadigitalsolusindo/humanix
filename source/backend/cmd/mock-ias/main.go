// Perintah mock-ias: server IAS tiruan untuk dev/uji jurnal payroll tanpa kredensial IAS nyata.
// Menyimpan jurnal di memori, memverifikasi tanda tangan HMAC klien, idempoten per (source, ref),
// dan bisa mengirim webhook bertanda tangan ke Eraya HR saat status jurnal diubah lewat endpoint /_mock.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"eraya-hr/backend/internal/integration/ias"
)

type storedJournal struct {
	ID     string
	Source string
	Ref    string
	Date   string
	Memo   string
	Status string
	Number string
	Lines  []ias.JournalLine
	Total  int64
}

type mockIAS struct {
	key           string
	secret        string
	webhookURL    string
	webhookSecret string
	hc            *http.Client

	mu       sync.Mutex
	journals map[string]*storedJournal
	seq      int
}

func (m *mockIAS) journalJSON(j *storedJournal) map[string]any {
	number := j.Number
	return map[string]any{
		"id": j.ID, "source": j.Source, "ref": j.Ref, "date": j.Date, "memo": j.Memo,
		"status": j.Status, "number": number, "total": ias.FormatRupiah(j.Total), "lines": j.Lines,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (m *mockIAS) verify(r *http.Request, body []byte) bool {
	if r.Header.Get("X-Siak-Key") != m.key {
		return false
	}
	ts := r.Header.Get("X-Siak-Timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	diff := time.Now().Unix() - sec
	if diff < 0 {
		diff = -diff
	}
	if diff > 300 {
		return false
	}
	want := ias.Sign(m.secret, ts, r.Method, r.URL.RequestURI(), body)
	return hmac.Equal([]byte(strings.ToLower(r.Header.Get("X-Siak-Signature"))), []byte(want))
}

func (m *mockIAS) serveHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/healthz":
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/journals":
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		if !m.verify(r, body) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "tanda tangan tidak valid"})
			return
		}
		var in ias.JournalInput
		if err := json.Unmarshal(body, &in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON tidak valid"})
			return
		}
		if in.Source == "" || in.Ref == "" || len(in.Lines) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "source, ref, dan lines wajib diisi"})
			return
		}
		var debit, credit int64
		for _, l := range in.Lines {
			if l.AccountCode == "" || l.Debit < 0 || l.Credit < 0 || (l.Debit > 0 && l.Credit > 0) || (l.Debit == 0 && l.Credit == 0) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "baris jurnal tidak valid"})
				return
			}
			debit += l.Debit
			credit += l.Credit
		}
		if debit != credit {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("jurnal tidak seimbang: debit %d, kredit %d", debit, credit)})
			return
		}
		key := in.Source + "\x00" + in.Ref
		m.mu.Lock()
		if existing, ok := m.journals[key]; ok {
			m.mu.Unlock()
			log.Printf("mock-ias: jurnal duplikat (idempoten) %s %s -> %s", in.Source, in.Ref, existing.Number)
			writeJSON(w, http.StatusOK, m.journalJSON(existing))
			return
		}
		m.seq++
		j := &storedJournal{
			ID: fmt.Sprintf("mock-jrn-%04d", m.seq), Source: in.Source, Ref: in.Ref, Date: in.Date, Memo: in.Memo,
			Status: "draft", Number: fmt.Sprintf("JRN/%s/%04d", strings.ReplaceAll(in.Date, "-", ""), m.seq),
			Lines: in.Lines, Total: debit,
		}
		m.journals[key] = j
		resp := m.journalJSON(j)
		m.mu.Unlock()
		log.Printf("mock-ias: jurnal draf diterima %s %s number=%s total=%d sen baris=%d", in.Source, in.Ref, j.Number, j.Total, len(in.Lines))
		writeJSON(w, http.StatusCreated, resp)
		return
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.EscapedPath(), "/api/v1/journals/"):
		if !m.verify(r, nil) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "tanda tangan tidak valid"})
			return
		}
		source, ref, ok := splitJournalPath(r.URL.EscapedPath())
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
			return
		}
		m.mu.Lock()
		j, found := m.journals[source+"\x00"+ref]
		var resp map[string]any
		if found {
			resp = m.journalJSON(j)
		}
		m.mu.Unlock()
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "jurnal tidak ditemukan"})
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.EscapedPath(), "/_mock/journals/"):
		// Endpoint bantu dev: POST /_mock/journals/{source}/{ref}/post|reverse
		rest := strings.TrimPrefix(r.URL.EscapedPath(), "/_mock/journals/")
		idx := strings.LastIndex(rest, "/")
		if idx <= 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "path tidak dikenal"})
			return
		}
		action := rest[idx+1:]
		source, ref, ok := splitEscapedPair(rest[:idx])
		if !ok || (action != "post" && action != "reverse") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "path tidak dikenal"})
			return
		}
		m.mu.Lock()
		j, found := m.journals[source+"\x00"+ref]
		if !found {
			m.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "jurnal tidak ditemukan"})
			return
		}
		event := "journal.posted"
		j.Status = "posted"
		if action == "reverse" {
			event = "journal.reversed"
			j.Status = "reversed"
		}
		resp := m.journalJSON(j)
		m.mu.Unlock()
		if err := m.sendWebhook(event, j); err != nil {
			log.Printf("mock-ias: webhook gagal: %v", err)
		}
		log.Printf("mock-ias: status jurnal %s %s -> %s", source, ref, j.Status)
		writeJSON(w, http.StatusOK, resp)
		return
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
	}
}

func splitEscapedPair(s string) (string, string, bool) {
	i := strings.Index(s, "/")
	if i <= 0 || i == len(s)-1 {
		return "", "", false
	}
	a, err1 := url.PathUnescape(s[:i])
	b, err2 := url.PathUnescape(s[i+1:])
	if err1 != nil || err2 != nil || a == "" || b == "" {
		return "", "", false
	}
	return a, b, true
}

func splitJournalPath(escaped string) (string, string, bool) {
	rest := strings.TrimPrefix(escaped, "/api/v1/journals/")
	return splitEscapedPair(rest)
}

func (m *mockIAS) sendWebhook(event string, j *storedJournal) error {
	if m.webhookURL == "" || m.webhookSecret == "" {
		return nil
	}
	payload := map[string]any{
		"event": event,
		"detail": map[string]any{
			"id": j.ID, "ref": j.Ref, "source": j.Source, "number": j.Number, "status": j.Status,
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(m.webhookSecret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	req, err := http.NewRequest(http.MethodPost, m.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Siak-Event", event)
	req.Header.Set("X-Siak-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	resp, err := m.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HR membalas %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	log.Printf("mock-ias: webhook %s %s terkirim", event, j.Ref)
	return nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "alamat listen")
	key := flag.String("key", "sk_mock_local", "nilai X-Siak-Key yang diterima")
	secret := flag.String("secret", "ss_mock_local", "secret HMAC klien")
	webhookURL := flag.String("webhook-url", "", "URL webhook Eraya HR, mis. http://127.0.0.1:8084/api/integrations/ias/webhook")
	webhookSecret := flag.String("webhook-secret", "", "secret HMAC webhook (sama dengan IAS_WEBHOOK_SECRET di API)")
	flag.Parse()

	m := &mockIAS{
		key: *key, secret: *secret, webhookURL: *webhookURL, webhookSecret: *webhookSecret,
		hc: &http.Client{Timeout: 10 * time.Second}, journals: map[string]*storedJournal{},
	}
	srv := &http.Server{Addr: *addr, Handler: http.HandlerFunc(m.serveHTTP), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("mock-ias mendengarkan di http://%s (key=%s)", *addr, *key)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
