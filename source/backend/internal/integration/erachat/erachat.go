// Package erachat menghubungkan karyawan dengan akun EraChat mereka: mengirim daftar karyawan aktif per perusahaan
// (nama, jabatan, departemen; tanpa data pribadi lain) dan membuat link sekali pakai untuk menautkan akun.
// Tautannya disimpan di EraChat, bukan di HR.
package erachat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/httpx"
)

type Service struct {
	pool   *pgxpool.Pool
	emp    *employee.Service
	url    string // alamat web EraChat; web itu meneruskan /api ke server-nya
	secret string
	web    string // alamat web HR, untuk tautan di notifikasi
	http   *http.Client
}

// New: url atau secret kosong = fitur mati.
func New(pool *pgxpool.Pool, emp *employee.Service, url, secret, webURL string) *Service {
	return &Service{pool: pool, emp: emp, web: strings.TrimRight(webURL, "/"), url: url, secret: secret, http: &http.Client{Timeout: 15 * time.Second,
		// Pengalihan tidak diikuti: header Authorization tidak boleh terbawa ke alamat lain.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (s *Service) Enabled() bool { return s.url != "" && s.secret != "" }

var errNotFound = errors.New("tidak ditemukan di EraChat")

// call memanggil API bot EraChat; out nil = isi jawaban diabaikan.
func (s *Service) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+"/api/v1/bot-api/companies/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var e struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		if out == nil {
			return nil
		}
		return json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(out)
	default:
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		// 404 tanpa kode EraChat berarti alamatnya salah, bukan "belum terhubung".
		if res.StatusCode == http.StatusNotFound && e.Error.Code == "not_found" {
			return errNotFound
		}
		return fmt.Errorf("erachat menjawab %d: %s %s", res.StatusCode, e.Error.Code, e.Error.Message)
	}
}

type person struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Position   string `json:"position"`
	Department string `json:"department"`
}

// EraChat menolak teks di atas 200 karakter; satu nama kepanjangan tidak boleh menggagalkan seluruh perusahaan.
const selectPeople = `SELECT e.id::text, left(btrim(e.name),200), left(COALESCE(p.name,''),200), left(COALESCE(d.name,''),200)
	FROM employees e LEFT JOIN positions p ON p.id = e.position_id LEFT JOIN departments d ON d.id = e.department_id
	WHERE e.company_id=$1 AND e.status='active' AND btrim(e.name) <> '' AND ($2::uuid IS NULL OR e.id=$2) ORDER BY e.id`

func (s *Service) people(ctx context.Context, companyID uuid.UUID, only *uuid.UUID) (company string, out []person, err error) {
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT left(name,200) FROM companies WHERE id=$1`, companyID).Scan(&company); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectPeople, companyID, only)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[person])
		return err
	})
	return company, out, err
}

// Sync mengganti daftar karyawan satu perusahaan di EraChat. Yang tidak aktif lagi hilang dari daftar dan tautannya putus.
func (s *Service) Sync(ctx context.Context, companyID uuid.UUID) error {
	name, people, err := s.people(ctx, companyID, nil)
	if err != nil {
		return err
	}
	return s.call(ctx, http.MethodPut, companyID.String()+"/people", map[string]any{"name": name, "people": people}, nil)
}

type message struct {
	ID       string `json:"id"`
	PersonID string `json:"person_id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
}

// batch: batas EraChat per permintaan.
const batch = 50

// SendNotifications meneruskan notifikasi baru yang belum dibaca ke Bot HR dan mengembalikan jumlahnya. Hanya judul dan tautan:
// ringkasannya (alasan cuti, nominal) tetap di HR. Yang gagal dicoba lagi pada putaran berikutnya; EraChat mengabaikan id yang
// sudah diterima dan pegawai yang belum menautkan akun. Lebih dari sehari dianggap basi, mis. saat fitur baru dinyalakan.
// Tautan hanya untuk peran yang boleh membuka web HR; bawaannya pegawai hanya mobile.
func (s *Service) SendNotifications(ctx context.Context, companyID uuid.UUID) (int, error) {
	total := 0
	for {
		var msgs []message
		if err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE notifications n SET chat_pending=false WHERE company_id=$1 AND chat_pending AND (read_at IS NOT NULL OR created_at < now() - interval '1 day'
				OR NOT EXISTS (SELECT 1 FROM employees e WHERE e.company_id=n.company_id AND e.account_id=n.account_id AND e.status='active'))`, companyID); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT n.id::text, (SELECT e.id::text FROM employees e WHERE e.company_id=n.company_id AND e.account_id=n.account_id AND e.status='active' ORDER BY e.id LIMIT 1),
					left(n.title,200), CASE WHEN n.link LIKE '/%' AND EXISTS (SELECT 1 FROM company_members m JOIN roles r ON r.id=m.role_id
						WHERE m.company_id=n.company_id AND m.account_id=n.account_id AND (r.name='owner' OR EXISTS (
							SELECT 1 FROM role_permissions rp WHERE rp.role_id=r.id AND rp.module='web' AND rp.action='view'))) THEN $2 || n.link ELSE '' END
				FROM notifications n WHERE n.company_id=$1 AND n.chat_pending ORDER BY n.created_at, n.id LIMIT $3`, companyID, s.web, batch)
			if err != nil {
				return err
			}
			msgs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[message])
			return err
		}); err != nil || len(msgs) == 0 {
			return total, err
		}
		if err := s.call(ctx, http.MethodPost, companyID.String()+"/messages", map[string]any{"messages": msgs}, nil); err != nil {
			return total, err
		}
		ids := make([]string, len(msgs))
		for i, m := range msgs {
			ids[i] = m.ID
		}
		if err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE notifications SET chat_pending=false WHERE company_id=$1 AND id = ANY($2::uuid[])`, companyID, ids)
			return err
		}); err != nil {
			return total, err
		}
		total += len(msgs)
	}
}

type Status struct {
	Enabled     bool       `json:"enabled"`
	Linked      bool       `json:"linked"`
	URL         string     `json:"url,omitempty"` // web EraChat untuk panel Chat
	Username    string     `json:"username,omitempty"`
	DisplayName string     `json:"display_name,omitempty"`
	LinkedAt    *time.Time `json:"linked_at,omitempty"`
}

func linkPath(companyID, employeeID uuid.UUID) string {
	return companyID.String() + "/people/" + employeeID.String() + "/link"
}

func (s *Service) Status(ctx context.Context, companyID, employeeID uuid.UUID) (Status, error) {
	st := Status{Enabled: true, URL: s.url}
	err := s.call(ctx, http.MethodGet, linkPath(companyID, employeeID), nil, &st)
	if errors.Is(err, errNotFound) {
		return st, nil
	}
	st.Linked = err == nil
	return st, err
}

// Link membuat link sekali pakai (berlaku 10 menit) untuk menautkan akun EraChat ke karyawan ini.
func (s *Service) Link(ctx context.Context, companyID, accountID, employeeID uuid.UUID) (string, error) {
	company, people, err := s.people(ctx, companyID, &employeeID)
	if err != nil {
		return "", err
	}
	if len(people) == 0 {
		return "", employee.ErrNotLinked
	}
	p := people[0]
	var out struct{ Code string }
	if err := s.call(ctx, http.MethodPost, linkPath(companyID, employeeID),
		map[string]string{"company_name": company, "name": p.Name, "position": p.Position, "department": p.Department}, &out); err != nil {
		return "", err
	}
	// Setelah '#' supaya kode tidak masuk log server.
	return s.url + "/#hubungkan=" + out.Code, s.log(ctx, companyID, accountID, employeeID, "erachat.link_code")
}

func (s *Service) Unlink(ctx context.Context, companyID, accountID, employeeID uuid.UUID) error {
	if err := s.call(ctx, http.MethodDelete, linkPath(companyID, employeeID), nil, nil); err != nil {
		return err
	}
	return s.log(ctx, companyID, accountID, employeeID, "erachat.unlink")
}

func (s *Service) log(ctx context.Context, companyID, accountID, employeeID uuid.UUID, action string) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return activity.Log(ctx, tx, companyID, &accountID, action, "employee", employeeID.String(), nil)
	})
}

type Handler struct {
	svc  *Service
	auth *auth.Service
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, auth: authSvc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.Authenticate)
		r.Get("/api/v1/me/erachat", h.status)
		r.Post("/api/v1/me/erachat/link", h.link)
		r.Delete("/api/v1/me/erachat/link", h.unlink)
	})
}

// me: karyawan milik akun yang login. ok false = galat sudah ditulis.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) (p auth.Principal, id uuid.UUID, ok bool) {
	p, _ = auth.From(r.Context())
	if !h.svc.Enabled() {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-001", "EraChat belum diaktifkan di server ini.", nil)
		return p, id, false
	}
	ref, err := h.svc.emp.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return p, id, false
	}
	return p, ref.ID, true
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	if !h.svc.Enabled() {
		httpx.JSON(w, http.StatusOK, Status{})
		return
	}
	p, id, ok := h.me(w, r)
	if !ok {
		return
	}
	st, err := h.svc.Status(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) link(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.me(w, r)
	if !ok {
		return
	}
	url, err := h.svc.Link(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"url": url})
}

func (h *Handler) unlink(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.me(w, r)
	if !ok {
		return
	}
	if err := h.svc.Unlink(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-002", "Akun Anda belum terhubung ke data karyawan. Hubungi admin HR.", nil)
		return
	}
	slog.Error("erachat", "err", err)
	httpx.Error(w, http.StatusBadGateway, "HR-CHAT-003", "EraChat tidak bisa dihubungi. Coba lagi sebentar lagi.", nil)
}
