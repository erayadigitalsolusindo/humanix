// Package ias: klien API publik IAS (Intelligent Accounting System) dengan tanda tangan HMAC-SHA256.
// Tanda tangan: hex(HMAC-SHA256(secret, ts "\n" METHOD "\n" RequestURI "\n" sha256hex(body))).
package ias

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("kredensial IAS belum diatur")

type Config struct {
	BaseURL string
	KeyID   string // sk_...
	Secret  string // ss_...
	HTTP    *http.Client
}

type Client struct {
	cfg Config
	hc  *http.Client
}

func New(cfg Config) *Client {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{cfg: cfg, hc: hc}
}

// Configured benar bila base URL, key id, dan secret sudah terisi.
func (c *Client) Configured() bool {
	return c.cfg.BaseURL != "" && c.cfg.KeyID != "" && c.cfg.Secret != ""
}

// Sign menghitung tanda tangan permintaan IAS.
func Sign(secret, ts, method, uri string, body []byte) string {
	h := sha256.Sum256(body)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "\n" + method + "\n" + uri + "\n" + hex.EncodeToString(h[:])))
	return hex.EncodeToString(m.Sum(nil))
}

// APIError adalah respons non-2xx dari IAS.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("IAS %d: %s", e.Status, e.Body) }

// Company adalah profil perusahaan pemilik kunci API (respons GET /api/v1/company).
type Company struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *Client) do(ctx context.Context, method, uri string, body []byte) ([]byte, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	var rdr io.Reader
	if len(body) > 0 {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+uri, rdr)
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Siak-Key", c.cfg.KeyID)
	req.Header.Set("X-Siak-Timestamp", ts)
	req.Header.Set("X-Siak-Signature", Sign(c.cfg.Secret, ts, method, uri, body))

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &APIError{Status: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	return raw, nil
}

// JournalLine satu baris jurnal eksternal IAS. Nominal disimpan dalam sen (1 rupiah = 100),
// tetapi di JSON dikirim/diterima sebagai string desimal rupiah (mis. "50000000.00") sesuai kontrak IAS.
type JournalLine struct {
	AccountCode string `json:"account_code"`
	Debit       int64  `json:"debit"`
	Credit      int64  `json:"credit"`
	Memo        string `json:"memo"`
}

// FormatRupiah mengubah sen menjadi string desimal rupiah dua angka desimal.
func FormatRupiah(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// parseRupiah menerima angka JSON atau string desimal dalam rupiah dan mengembalikan sen.
func parseRupiah(raw json.RawMessage) (int64, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(raw, &str); err != nil {
			return 0, err
		}
		s = strings.TrimSpace(str)
	}
	if s == "" {
		return 0, nil
	}
	if strings.ContainsAny(s, "eE+") {
		return 0, fmt.Errorf("nominal tidak valid: %s", s)
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("nominal lebih dari 2 desimal: %s", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, fmt.Errorf("nominal tidak valid: %s", s)
	}
	if len(frac) == 1 {
		frac += "0"
	}
	f := int64(0)
	if frac != "" {
		if f, err = strconv.ParseInt(frac, 10, 64); err != nil || f < 0 {
			return 0, fmt.Errorf("nominal tidak valid: %s", s)
		}
	}
	cents := w*100 + f
	if neg {
		cents = -cents
	}
	return cents, nil
}

func (l JournalLine) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		AccountCode string `json:"account_code"`
		Debit       string `json:"debit"`
		Credit      string `json:"credit"`
		Memo        string `json:"memo"`
	}{l.AccountCode, FormatRupiah(l.Debit), FormatRupiah(l.Credit), l.Memo})
}

func (l *JournalLine) UnmarshalJSON(b []byte) error {
	var raw struct {
		AccountCode string          `json:"account_code"`
		Debit       json.RawMessage `json:"debit"`
		Credit      json.RawMessage `json:"credit"`
		Memo        string          `json:"memo"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	d, err := parseRupiah(raw.Debit)
	if err != nil {
		return err
	}
	c, err := parseRupiah(raw.Credit)
	if err != nil {
		return err
	}
	l.AccountCode, l.Debit, l.Credit, l.Memo = raw.AccountCode, d, c, raw.Memo
	return nil
}

// JournalInput payload POST /api/v1/journals (source luar).
type JournalInput struct {
	Source string        `json:"source"`
	Ref    string        `json:"ref"`
	Date   string        `json:"date"`
	Memo   string        `json:"memo"`
	Lines  []JournalLine `json:"lines"`
}

// Journal respons jurnal eksternal IAS. Total dalam sen.
type Journal struct {
	ID     string        `json:"id"`
	Number *string       `json:"number"`
	Status string        `json:"status"`
	Date   string        `json:"date"`
	Total  int64         `json:"total"`
	Lines  []JournalLine `json:"lines"`
}

func (j *Journal) UnmarshalJSON(b []byte) error {
	var raw struct {
		ID     string          `json:"id"`
		Number *string         `json:"number"`
		Status string          `json:"status"`
		Date   string          `json:"date"`
		Total  json.RawMessage `json:"total"`
		Lines  []JournalLine   `json:"lines"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	t, err := parseRupiah(raw.Total)
	if err != nil {
		return err
	}
	*j = Journal{ID: raw.ID, Number: raw.Number, Status: raw.Status, Date: raw.Date, Total: t, Lines: raw.Lines}
	return nil
}

// PostJournal mengirim jurnal draf ke IAS: POST /api/v1/journals (scope journal:write).
// Idempoten per (source, ref); kirim ulang aman.
func (c *Client) PostJournal(ctx context.Context, in JournalInput) (Journal, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return Journal{}, err
	}
	raw, err := c.do(ctx, http.MethodPost, "/api/v1/journals", body)
	if err != nil {
		return Journal{}, err
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return Journal{}, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return j, nil
}

// GetJournal memeriksa status jurnal kiriman luar: GET /api/v1/journals/{source}/{ref} (scope journal:read).
func (c *Client) GetJournal(ctx context.Context, source, ref string) (Journal, error) {
	uri := "/api/v1/journals/" + url.PathEscape(source) + "/" + url.PathEscape(ref)
	raw, err := c.do(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return Journal{}, err
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return Journal{}, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return j, nil
}

// GetCompany memeriksa koneksi dan mengambil profil perusahaan IAS: GET /api/v1/company (scope master:read).
func (c *Client) GetCompany(ctx context.Context) (Company, error) {
	raw, err := c.do(ctx, http.MethodGet, "/api/v1/company", nil)
	if err != nil {
		return Company{}, err
	}
	var co Company
	if err := json.Unmarshal(raw, &co); err != nil {
		return Company{}, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return co, nil
}

// Account akun COA IAS (subset kolom GET /api/v1/accounts).
type Account struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Class   string `json:"class"`
	IsGroup bool   `json:"is_group"`
	Active  bool   `json:"active"`
}

// GetAccounts mengambil bagan akun IAS: GET /api/v1/accounts (scope master:read).
func (c *Client) GetAccounts(ctx context.Context) ([]Account, error) {
	raw, err := c.do(ctx, http.MethodGet, "/api/v1/accounts", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Accounts []Account `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("respons IAS tidak valid: %w", err)
	}
	return out.Accounts, nil
}
