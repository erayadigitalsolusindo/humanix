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
	"net/mail"
	"regexp"
	"strings"
	"sync"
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

var (
	errNotFound  = errors.New("tidak ditemukan di EraChat")
	errConflict  = errors.New("ditolak EraChat")
	errNoAccount = errors.New("akun EraChat belum terhubung")
	errLinked    = errors.New("akun EraChat sudah terhubung")
	errTaken     = errors.New("username atau email sudah dipakai di EraChat")
	errInvalid   = errors.New("username atau email ditolak EraChat")
)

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
		return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
	default:
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		// 404 tanpa kode EraChat berarti alamatnya salah, bukan "belum terhubung".
		if res.StatusCode == http.StatusNotFound && e.Error.Code == "not_found" {
			return errNotFound
		}
		switch {
		case res.StatusCode == http.StatusConflict && e.Error.Code == "taken":
			return errTaken
		case res.StatusCode == http.StatusConflict && e.Error.Code == "linked":
			return errLinked
		case res.StatusCode == http.StatusConflict:
			return errConflict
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
	// Terisi = akun buatan HR yang belum pernah dipakai; kata sandi sementaranya berlaku sampai saat itu.
	TempUntil *time.Time `json:"temp_password_until,omitempty"`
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

// PanelPass meminta izin satu menit supaya karyawan ini masuk ke panel Chat tanpa kata sandi EraChat. key = login HR di perambannya.
// Hanya untuk karyawan milik akun yang login; jangan pernah menerima id karyawan dari permintaan.
func (s *Service) PanelPass(ctx context.Context, companyID, employeeID uuid.UUID, key string) (string, error) {
	var out struct{ Pass string }
	err := s.call(ctx, http.MethodPost, companyID.String()+"/people/"+employeeID.String()+"/panel", map[string]string{"key": key}, &out)
	if errors.Is(err, errNotFound) {
		err = errNoAccount
	}
	return out.Pass, err
}

// Link membuat link sekali pakai (berlaku 10 menit) bagi karyawan itu sendiri untuk menautkan akun EraChat-nya.
func (s *Service) Link(ctx context.Context, companyID, accountID, employeeID uuid.UUID) (string, error) {
	return s.newLink(ctx, companyID, accountID, employeeID, false)
}

// Invite membuat link sekali pakai (berlaku 3 hari) untuk diberikan ke karyawan: ia membuat akun dengan kata sandinya sendiri, atau
// masuk dengan akun yang sudah ada. Yang sudah terhubung harus diputus dulu, supaya link ini tidak bisa menggantikan orangnya diam-diam.
func (s *Service) Invite(ctx context.Context, companyID, accountID, employeeID uuid.UUID) (string, error) {
	if st, err := s.Status(ctx, companyID, employeeID); err != nil {
		return "", err
	} else if st.Linked {
		return "", errLinked
	}
	return s.newLink(ctx, companyID, accountID, employeeID, true)
}

// NewAccount: kata sandi sementara hanya ada di jawaban ini. Jangan disimpan atau dicatat di mana pun.
type NewAccount struct {
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	ExpiresAt time.Time `json:"expires_at"`
}

// CreateAccount membuat akun EraChat yang langsung terhubung, dengan kata sandi sementara 3 hari yang wajib diganti saat pertama masuk.
// Akun buatan HR yang belum pernah dipakai bisa dibuat ulang; EraChat menolak akun yang sudah dipakai.
func (s *Service) CreateAccount(ctx context.Context, companyID, accountID, employeeID uuid.UUID, username, email string) (NewAccount, error) {
	var out NewAccount
	company, people, err := s.people(ctx, companyID, &employeeID)
	if err != nil {
		return out, err
	}
	if len(people) == 0 {
		return out, employee.ErrNotLinked
	}
	p := people[0]
	body := map[string]string{"company_name": company, "name": p.Name, "position": p.Position, "department": p.Department, "username": username, "email": email}
	path := companyID.String() + "/people/" + employeeID.String() + "/account"
	if err := s.call(ctx, http.MethodPost, path, body, &out); err != nil {
		return out, err
	}
	return out, s.log(ctx, companyID, accountID, employeeID, "erachat.account")
}

type Candidate struct {
	ID         string `json:"id"`
	EmployeeNo string `json:"employee_no"`
	Name       string `json:"name"`
	Department string `json:"department"`
}

type Unlinked struct {
	Enabled bool        `json:"enabled"`
	Linked  int         `json:"linked"` // karyawan aktif yang sudah terhubung
	Items   []Candidate `json:"items"`
}

// Unlinked: karyawan aktif yang belum terhubung ke akun EraChat.
func (s *Service) Unlinked(ctx context.Context, companyID uuid.UUID) (Unlinked, error) {
	out := Unlinked{Enabled: true, Items: []Candidate{}}
	var remote struct {
		PersonIDs []string `json:"person_ids"`
	}
	if err := s.call(ctx, http.MethodGet, companyID.String()+"/links", nil, &remote); err != nil {
		return out, err
	}
	linked := make(map[string]bool, len(remote.PersonIDs))
	for _, id := range remote.PersonIDs {
		linked[id] = true
	}
	return out, db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.id::text, e.employee_no, btrim(e.name), COALESCE(d.name,'')
			FROM employees e LEFT JOIN departments d ON d.id = e.department_id
			WHERE e.company_id=$1 AND e.status='active' AND btrim(e.name) <> '' ORDER BY lower(btrim(e.name)), e.id`, companyID)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
		for _, c := range all {
			if linked[c.ID] {
				out.Linked++
			} else {
				out.Items = append(out.Items, c)
			}
		}
		return err
	})
}

const (
	maxInvites    = 50 // per permintaan; web memecah daftar yang lebih panjang
	inviteWorkers = 8
	inviteTimeout = 30 * time.Second // di bawah batas proxy (umumnya 60 detik)
)

type Invited struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Status     string    `json:"status"` // created | linked | not_found | failed
	URL        string    `json:"url,omitempty"`
}

// InviteMany sama dengan Invite untuk tiap karyawan; kegagalan satu orang hanya tercatat pada orang itu. Galat hanya bila semuanya gagal.
func (s *Service) InviteMany(ctx context.Context, companyID, accountID uuid.UUID, ids []uuid.UUID) ([]Invited, error) {
	ctx, cancel := context.WithTimeout(ctx, inviteTimeout)
	defer cancel()
	out, errs := make([]Invited, len(ids)), make([]error, len(ids))
	slots := make(chan struct{}, inviteWorkers)
	var wg sync.WaitGroup
	for i, id := range ids {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			url, err := s.Invite(ctx, companyID, accountID, id)
			out[i] = Invited{EmployeeID: id, Status: "created", URL: url}
			switch {
			case errors.Is(err, errLinked):
				out[i] = Invited{EmployeeID: id, Status: "linked"}
			case errors.Is(err, employee.ErrNotLinked):
				out[i] = Invited{EmployeeID: id, Status: "not_found"}
			case err != nil:
				out[i], errs[i] = Invited{EmployeeID: id, Status: "failed"}, err
			}
		})
	}
	wg.Wait()
	failed, first := 0, error(nil)
	for i, err := range errs {
		if err != nil {
			slog.Error("erachat invite", "employee_id", ids[i], "err", err)
			failed, first = failed+1, err
		}
	}
	if failed == len(ids) {
		return nil, first
	}
	return out, nil
}

func (s *Service) newLink(ctx context.Context, companyID, accountID, employeeID uuid.UUID, invite bool) (string, error) {
	company, people, err := s.people(ctx, companyID, &employeeID)
	if err != nil {
		return "", err
	}
	if len(people) == 0 {
		return "", employee.ErrNotLinked
	}
	p, action := people[0], "erachat.link_code"
	body := map[string]any{"company_name": company, "name": p.Name, "position": p.Position, "department": p.Department}
	if invite {
		action = "erachat.invite"
		var email string // hanya sebagai isian awal formulir daftar
		if err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT CASE WHEN length(email) <= 254 THEN lower(btrim(email)) ELSE '' END FROM employees WHERE id=$1`, employeeID).Scan(&email)
		}); err != nil {
			return "", err
		}
		body["invite"], body["email"] = true, email
	}
	var out struct{ Code string }
	if err := s.call(ctx, http.MethodPost, linkPath(companyID, employeeID), body, &out); err != nil {
		return "", err
	}
	// Setelah '#' supaya kode tidak masuk log server.
	return s.url + "/#hubungkan=" + out.Code, s.log(ctx, companyID, accountID, employeeID, action)
}

func (s *Service) Unlink(ctx context.Context, companyID, accountID, employeeID uuid.UUID) error {
	if err := s.call(ctx, http.MethodDelete, linkPath(companyID, employeeID), nil, nil); err != nil {
		return err
	}
	return s.log(ctx, companyID, accountID, employeeID, "erachat.unlink")
}

// Community = komunitas privat perusahaan di EraChat; anggotanya persis karyawan aktif yang akunnya terhubung. Diatur EraChat dari
// daftar karyawan, jadi HR tidak menambah atau mengeluarkan orang satu per satu.
type Community struct {
	Exists      bool   `json:"exists"`
	Title       string `json:"title,omitempty"`
	MemberCount int    `json:"member_count"`
	Owner       string `json:"owner"` // nama karyawan pemilik; kosong = tidak ada
	Mine        bool   `json:"mine"`  // pemiliknya karyawan milik akun yang login
	Trashed     bool   `json:"trashed"`
}

type remoteCommunity struct {
	Title         string `json:"title"`
	MemberCount   int    `json:"member_count"`
	OwnerPersonID string `json:"owner_person_id"`
	Trashed       bool   `json:"trashed"`
}

func (s *Service) named(ctx context.Context, companyID, accountID uuid.UUID, r remoteCommunity) (Community, error) {
	c := Community{Exists: true, Title: r.Title, MemberCount: r.MemberCount, Trashed: r.Trashed}
	owner, err := uuid.Parse(r.OwnerPersonID)
	if err != nil {
		return c, nil
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT name, account_id IS NOT DISTINCT FROM $2 FROM employees WHERE id=$1`, owner, accountID).Scan(&c.Owner, &c.Mine)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return c, err
}

func (s *Service) Community(ctx context.Context, companyID, accountID uuid.UUID) (Community, error) {
	var r remoteCommunity
	if err := s.call(ctx, http.MethodGet, companyID.String()+"/community", nil, &r); errors.Is(err, errNotFound) {
		return Community{}, nil
	} else if err != nil {
		return Community{}, err
	}
	return s.named(ctx, companyID, accountID, r)
}

const maxTitle = 100 // batas judul EraChat

// OwnCommunity menjadikan karyawan ini pemilik komunitas perusahaan, dan membuatnya bila belum ada.
func (s *Service) OwnCommunity(ctx context.Context, companyID, accountID, employeeID uuid.UUID) (Community, error) {
	title, _, err := s.people(ctx, companyID, &employeeID)
	if err != nil {
		return Community{}, err
	}
	if t := []rune(title); len(t) > maxTitle {
		title = string(t[:maxTitle])
	}
	var r remoteCommunity
	if err := s.call(ctx, http.MethodPut, companyID.String()+"/community", map[string]string{"person_id": employeeID.String(), "title": title}, &r); errors.Is(err, errConflict) {
		return Community{}, errNoAccount
	} else if err != nil {
		return Community{}, err
	}
	if err := s.log(ctx, companyID, accountID, employeeID, "erachat.community_owner"); err != nil {
		return Community{}, err
	}
	return s.named(ctx, companyID, accountID, r)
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
		r.Post("/api/v1/me/erachat/panel", h.panelPass)
		r.Delete("/api/v1/me/erachat/link", h.unlink)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/erachat", h.employeeStatus)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/employees/{id}/erachat/invite", h.invite)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/employees/{id}/erachat/account", h.createAccount)
		r.With(auth.Require("employees", "edit")).Delete("/api/v1/employees/{id}/erachat/link", h.unlinkEmployee)
		r.With(auth.Require("employees", "edit")).Get("/api/v1/erachat/unlinked", h.unlinked)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/erachat/invites", h.inviteMany)
		r.With(auth.Require("settings", "edit")).Get("/api/v1/erachat/community", h.community)
		r.With(auth.Require("settings", "edit")).Put("/api/v1/erachat/community", h.ownCommunity)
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

func (h *Handler) panelPass(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.me(w, r)
	if !ok {
		return
	}
	var in struct {
		Key string `json:"key"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	pass, err := h.svc.PanelPass(r.Context(), p.CompanyID, id, in.Key)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"pass": pass})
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

// employee: karyawan di alamat. ok false = galat sudah ditulis.
func (h *Handler) employee(w http.ResponseWriter, r *http.Request) (p auth.Principal, id uuid.UUID, ok bool) {
	p, _ = auth.From(r.Context())
	if !h.svc.Enabled() {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-001", "EraChat belum diaktifkan di server ini.", nil)
		return p, id, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-006", "Karyawan aktif tidak ditemukan.", nil)
		return p, id, false
	}
	return p, id, true
}

func (h *Handler) employeeStatus(w http.ResponseWriter, r *http.Request) {
	if !h.svc.Enabled() {
		httpx.JSON(w, http.StatusOK, Status{})
		return
	}
	p, id, ok := h.employee(w, r)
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

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.employee(w, r)
	if !ok {
		return
	}
	url, err := h.svc.Invite(r.Context(), p.CompanyID, p.AccountID, id)
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-006", "Karyawan aktif tidak ditemukan.", nil)
		return
	} else if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"url": url})
}

var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`) // aturan EraChat

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.employee(w, r)
	if !ok {
		return
	}
	var in struct {
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	in.Username, in.Email = strings.ToLower(strings.TrimSpace(in.Username)), strings.ToLower(strings.TrimSpace(in.Email))
	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email || len(in.Email) > 254 || !usernameRe.MatchString(in.Username) {
		writeErr(w, errInvalid)
		return
	}
	acc, err := h.svc.CreateAccount(r.Context(), p.CompanyID, p.AccountID, id, in.Username, in.Email)
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-006", "Karyawan aktif tidak ditemukan.", nil)
		return
	} else if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, acc)
}

func (h *Handler) unlinked(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if !h.svc.Enabled() {
		httpx.JSON(w, http.StatusOK, Unlinked{Items: []Candidate{}})
		return
	}
	u, err := h.svc.Unlinked(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) inviteMany(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if !h.svc.Enabled() {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-001", "EraChat belum diaktifkan di server ini.", nil)
		return
	}
	var in struct {
		EmployeeIDs []uuid.UUID `json:"employee_ids"`
	}
	err := httpx.Decode(r, &in)
	seen := map[uuid.UUID]bool{} // link kedua untuk orang yang sama membatalkan yang pertama
	for _, id := range in.EmployeeIDs {
		seen[id] = true
	}
	if n := len(in.EmployeeIDs); err != nil || n == 0 || n > maxInvites || len(seen) != n {
		httpx.Error(w, http.StatusBadRequest, "HR-CHAT-007", "Pilih 1 sampai 50 karyawan, masing-masing sekali.", nil)
		return
	}
	items, err := h.svc.InviteMany(r.Context(), p.CompanyID, p.AccountID, in.EmployeeIDs)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) unlinkEmployee(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.employee(w, r)
	if !ok {
		return
	}
	if err := h.svc.Unlink(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) community(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if !h.svc.Enabled() {
		httpx.JSON(w, http.StatusOK, Community{})
		return
	}
	c, err := h.svc.Community(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

// ownCommunity: pemiliknya selalu karyawan milik akun yang login.
func (h *Handler) ownCommunity(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.me(w, r)
	if !ok {
		return
	}
	c, err := h.svc.OwnCommunity(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoAccount):
		httpx.Error(w, http.StatusConflict, "HR-CHAT-004", "Hubungkan akun EraChat Anda dulu; pemilik komunitas harus punya akun yang terhubung.", nil)
		return
	case errors.Is(err, errTaken):
		httpx.Error(w, http.StatusConflict, "HR-CHAT-008", "Username atau email itu sudah dipakai di EraChat. Ganti, atau beri karyawan link undangan bila itu akunnya sendiri.", nil)
		return
	case errors.Is(err, errInvalid):
		httpx.Error(w, http.StatusBadRequest, "HR-CHAT-009", "Periksa isiannya: username 3-32 karakter (huruf kecil, angka, garis bawah) dan email yang benar.", nil)
		return
	case errors.Is(err, errLinked):
		httpx.Error(w, http.StatusConflict, "HR-CHAT-005", "Karyawan ini sudah terhubung ke akun EraChat. Putuskan dulu bila akunnya salah.", nil)
		return
	}
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusNotFound, "HR-CHAT-002", "Akun Anda belum terhubung ke data karyawan. Hubungi admin HR.", nil)
		return
	}
	slog.Error("erachat", "err", err)
	httpx.Error(w, http.StatusBadGateway, "HR-CHAT-003", "EraChat tidak bisa dihubungi. Coba lagi sebentar lagi.", nil)
}
