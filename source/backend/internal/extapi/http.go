package extapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/attendance"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/leave"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
)

const (
	maxSkew      = 5 * time.Minute
	maxExtBody   = 1 << 20
	loginMaxFail = 5
	loginWindow  = 15 * time.Minute
)

var nonceRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

type Handler struct {
	svc   *Service
	rdb   *redis.Client
	auth  *auth.Service
	emp   *employee.Service
	att   *attendance.Service
	org   *org.Service
	leave *leave.Service
	now   func() time.Time
}

func NewHandler(svc *Service, rdb *redis.Client, authSvc *auth.Service, emp *employee.Service, att *attendance.Service, orgSvc *org.Service, leaveSvc *leave.Service) *Handler {
	return &Handler{svc: svc, rdb: rdb, auth: authSvc, emp: emp, att: att, org: orgSvc, leave: leaveSvc, now: time.Now}
}

func (h *Handler) Routes(r chi.Router) {
	r.With(h.auth.Authenticate, auth.Require("api_clients", "view")).Get("/api/v1/api-clients", h.list)
	r.With(h.auth.Authenticate, auth.Require("api_clients", "edit")).Post("/api/v1/api-clients", h.create)
	r.With(h.auth.Authenticate, auth.Require("api_clients", "edit")).Put("/api/v1/api-clients/{id}", h.update)
	r.With(h.auth.Authenticate, auth.Require("api_clients", "edit")).Post("/api/v1/api-clients/{id}/rotate", h.rotate)
	r.With(h.auth.Authenticate, auth.Require("api_clients", "edit")).Delete("/api/v1/api-clients/{id}", h.revoke)

	r.Route("/api/ext/v1", func(r chi.Router) {
		r.Use(h.verify)
		r.Get("/ping", h.ping)
		r.With(scope("auth.login")).Post("/auth/login", h.login)
		r.With(scope("employees.read")).Get("/employees", h.employees)
		r.With(scope("employees.read")).Get("/employees/{id}", h.employee)
		r.With(scope("attendance.read")).Get("/attendance", h.attendance)
		r.With(scope("org.read")).Get("/branches", h.branches)
		r.With(scope("org.read")).Get("/departments", h.departments)
		r.With(scope("org.read")).Get("/positions", h.positions)
		r.With(scope("org.read")).Get("/shifts", h.shifts)
		r.With(scope("org.read")).Get("/holidays", h.holidays)
		r.With(scope("leave.read")).Get("/leave-types", h.leaveTypes)
		r.With(scope("leave.read")).Get("/leave-requests", h.leaveRequests)
		r.With(scope("leave.read")).Get("/employees/{id}/leave-balances", h.leaveBalances)
	})
}

// ---------- kelola kredensial (Bearer) ----------

func (h *Handler) fail(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-EXT-013", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EXT-014", "Kredensial API tidak ditemukan.", nil)
	default:
		slog.Error("extapi", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
	}
	return id, err == nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	out, err := h.svc.List(r.Context(), p.CompanyID)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "scopes": Scopes})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ClientInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	out, err := h.svc.Create(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in ClientInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	out, err := h.svc.Update(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) rotate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Rotate(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Revoke(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- gerbang HMAC ----------

type clientKey struct{}

func clientFrom(ctx context.Context) Client { c, _ := ctx.Value(clientKey{}).(Client); return c }

// clientIP: RemoteAddr setelah middleware RealIP. Di produksi API wajib di belakang nginx yang
// menimpa X-Real-IP/X-Forwarded-For, kalau tidak allowlist IP bisa dipalsukan lewat header.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func (h *Handler) verify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		key, ts, nonce, sig := r.Header.Get("X-Api-Key"), r.Header.Get("X-Api-Timestamp"), r.Header.Get("X-Api-Nonce"), r.Header.Get("X-Api-Signature")
		if key == "" || ts == "" || nonce == "" || sig == "" {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-001", "Header X-Api-Key, X-Api-Timestamp, X-Api-Nonce, dan X-Api-Signature wajib dikirim.", nil)
			return
		}
		sec, err := strconv.ParseInt(ts, 10, 64)
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-002", "X-Api-Timestamp harus detik unix.", nil)
			return
		}
		if d := h.now().Sub(time.Unix(sec, 0)); d > maxSkew || d < -maxSkew {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-003", "Selisih jam lebih dari 5 menit. Sinkronkan jam server Anda (NTP).", nil)
			return
		}
		if !nonceRe.MatchString(nonce) {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-004", "X-Api-Nonce harus 16–64 karakter [A-Za-z0-9_-].", nil)
			return
		}
		c, secret, err := h.svc.byKey(ctx, key)
		if errors.Is(err, ErrNotFound) {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-005", "Kredensial atau tanda tangan tidak valid.", nil)
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		if c.RevokedAt != nil {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-006", "Kredensial API sudah dicabut.", nil)
			return
		}
		ip := clientIP(r)
		if !c.ipAllowed(ip) {
			httpx.Error(w, http.StatusForbidden, "HR-EXT-007", "Alamat IP pemanggil tidak terdaftar pada kredensial ini.", map[string]any{"ip": ip})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxExtBody+1))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
			return
		}
		if len(body) > maxExtBody {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "HR-EXT-008", "Body melebihi 1 MB.", nil)
			return
		}
		want := Sign(secret, StringToSign(r.Method, r.URL.EscapedPath(), CanonicalQuery(r.URL.RawQuery), ts, nonce, body))
		if !hmac.Equal([]byte(want), []byte(strings.ToLower(sig))) {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-005", "Kredensial atau tanda tangan tidak valid.", nil)
			return
		}
		fresh, err := h.rdb.SetNX(ctx, "extapi:nonce:"+c.KeyID+":"+nonce, 1, 2*maxSkew+time.Minute).Result()
		if err != nil {
			slog.Error("extapi nonce", "err", err)
			httpx.Error(w, http.StatusServiceUnavailable, "HR-EXT-012", "Layanan pendukung sedang tidak tersedia. Coba lagi sebentar.", nil)
			return
		}
		if !fresh {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-009", "Nonce sudah pernah dipakai. Buat nonce baru untuk setiap permintaan.", nil)
			return
		}
		if wait, ok := h.rateLimit(ctx, c); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			httpx.Error(w, http.StatusTooManyRequests, "HR-EXT-010", "Batas permintaan per menit terlampaui.", nil)
			return
		}
		h.svc.touch(ctx, c.ID)
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, clientKey{}, c)))
	})
}

// rateLimit: jendela tetap per menit per kredensial. Redis gagal = izinkan (nonce sudah dicek).
func (h *Handler) rateLimit(ctx context.Context, c Client) (int, bool) {
	now := h.now()
	k := "extapi:rl:" + c.KeyID + ":" + strconv.FormatInt(now.Unix()/60, 10)
	n, err := h.rdb.Incr(ctx, k).Result()
	if err != nil {
		return 0, true
	}
	if n == 1 {
		h.rdb.Expire(ctx, k, 2*time.Minute)
	}
	return 60 - int(now.Unix()%60), n <= int64(c.RateLimit)
}

func scope(s string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !clientFrom(r.Context()).has(s) {
				httpx.Error(w, http.StatusForbidden, "HR-EXT-011", "Kredensial tidak punya scope "+s+".", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- endpoint eksternal ----------

func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	name, err := h.svc.companyName(r.Context(), c.CompanyID)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"server_time": h.now().UTC().Format(time.RFC3339),
		"company":     map[string]any{"id": c.CompanyID, "name": name},
		"client":      map[string]any{"name": c.Name, "key_id": c.KeyID, "scopes": c.Scopes, "rate_limit": c.RateLimit},
	})
}

// ExtEmployee: profil karyawan untuk aplikasi luar (tanpa NPWP, rekening, BPJS, alamat).
type ExtEmployee struct {
	ID               uuid.UUID  `json:"id"`
	EmployeeNo       string     `json:"employee_no"`
	NIK              string     `json:"nik"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Phone            string     `json:"phone"`
	Gender           string     `json:"gender"`
	BirthDate        *string    `json:"birth_date"`
	BranchName       string     `json:"branch_name"`
	DepartmentName   string     `json:"department_name"`
	PositionName     string     `json:"position_name"`
	ShiftName        string     `json:"shift_name"`
	EmploymentStatus string     `json:"employment_status"`
	JoinDate         string     `json:"join_date"`
	EndDate          *string    `json:"end_date"`
	Status           string     `json:"status"`
	AccountID        *uuid.UUID `json:"account_id"`
}

func toExt(e employee.Employee) ExtEmployee {
	return ExtEmployee{e.ID, e.EmployeeNo, e.NIK, e.Name, e.Email, e.Phone, e.Gender, e.BirthDate, e.BranchName,
		e.DepartmentName, e.PositionName, e.ShiftName, e.EmploymentStatus, e.JoinDate, e.EndDate, e.Status, e.AccountID}
}

type loginInput struct {
	Username string `json:"username"` // email atau nomor induk karyawan
	Password string `json:"password"`
	TOTP     string `json:"totp"` // kode autentikator 6 digit, wajib bila MFA akun aktif
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := clientFrom(ctx)
	var in loginInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" || in.Password == "" || len(in.Username) > 254 || len(in.Password) > 256 {
		httpx.Error(w, http.StatusBadRequest, "HR-EXT-013", "Input tidak valid.", map[string]any{"fields": map[string]string{"username": "wajib diisi", "password": "wajib diisi"}})
		return
	}
	failKey := "extapi:loginfail:" + c.KeyID + ":" + strings.ToLower(in.Username)
	if n, _ := h.rdb.Get(ctx, failKey).Int(); n >= loginMaxFail {
		ttl, _ := h.rdb.TTL(ctx, failKey).Result()
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(ttl.Seconds()))))
		httpx.Error(w, http.StatusTooManyRequests, "HR-EXT-022", "Terlalu banyak percobaan login gagal. Coba lagi nanti.", nil)
		return
	}
	email := in.Username
	if !strings.Contains(email, "@") {
		e, err := h.emp.LoginEmail(ctx, c.CompanyID, in.Username)
		if err != nil && !errors.Is(err, employee.ErrNotFound) {
			h.fail(w, err)
			return
		}
		email = e
	}
	ip := clientIP(r)
	m, err := auth.Member{}, auth.ErrBadCredentials
	if email != "" {
		m, err = h.auth.VerifyMember(ctx, c.CompanyID, email, in.Password, in.TOTP)
	}
	if errors.Is(err, auth.ErrMFARequired) {
		httpx.Error(w, http.StatusUnauthorized, "HR-EXT-023", "Akun memakai MFA: sertakan totp (kode 6 digit aplikasi autentikator).", map[string]any{"mfa_required": true})
		return
	}
	if errors.Is(err, auth.ErrMFALocked) {
		httpx.Error(w, http.StatusTooManyRequests, "HR-EXT-022", "Terlalu banyak percobaan login gagal. Coba lagi nanti.", nil)
		return
	}
	if errors.Is(err, auth.ErrBadCredentials) || errors.Is(err, auth.ErrNoAccess) || errors.Is(err, auth.ErrNoApp) || errors.Is(err, auth.ErrMFAInvalid) {
		n, _ := h.rdb.Incr(ctx, failKey).Result()
		if n == 1 {
			h.rdb.Expire(ctx, failKey, loginWindow)
		}
		var acct *uuid.UUID
		if m.Account.ID != uuid.Nil {
			acct = &m.Account.ID
		}
		if lerr := h.svc.logLogin(ctx, c, acct, in.Username, ip, false); lerr != nil {
			slog.Error("extapi login log", "err", lerr)
		}
		if errors.Is(err, auth.ErrNoAccess) {
			httpx.Error(w, http.StatusForbidden, "HR-EXT-021", "Akun ini bukan anggota perusahaan pemilik kredensial.", nil)
			return
		}
		if errors.Is(err, auth.ErrNoApp) {
			httpx.Error(w, http.StatusForbidden, "HR-EXT-025", "Akun ini tidak punya akses Eraya HR.", nil)
			return
		}
		if errors.Is(err, auth.ErrMFAInvalid) {
			httpx.Error(w, http.StatusUnauthorized, "HR-EXT-024", "Kode autentikator salah atau sudah dipakai.", nil)
			return
		}
		httpx.Error(w, http.StatusUnauthorized, "HR-EXT-020", "Username atau kata sandi salah.", nil)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.rdb.Del(ctx, failKey)
	var emp *ExtEmployee
	if ref, err := h.emp.ResolveForAccount(ctx, c.CompanyID, m.Account.ID); err == nil {
		if full, err := h.emp.Get(ctx, c.CompanyID, ref.ID); err == nil {
			x := toExt(full)
			emp = &x
		}
	}
	if err := h.svc.logLogin(ctx, c, &m.Account.ID, in.Username, ip, true); err != nil {
		slog.Error("extapi login log", "err", err)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"account":       m.Account,
		"role":          m.Role,
		"permissions":   m.Permissions,
		"employee":      emp,
		"login_at":      h.now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) employees(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	f := employee.ListFilter{Search: q.Get("q"), Status: q.Get("status"), Page: page, Limit: limit}
	if d := q.Get("department_id"); d != "" {
		id, err := uuid.Parse(d)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-EXT-013", "Input tidak valid.", map[string]any{"fields": map[string]string{"department_id": "harus UUID"}})
			return
		}
		f.DepartmentID = &id
	}
	res, err := h.emp.List(r.Context(), c.CompanyID, f)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]ExtEmployee, len(res.Items))
	for i, e := range res.Items {
		items[i] = toExt(e)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": items, "total": res.Total, "page": res.Page, "limit": res.Limit})
}

func (h *Handler) employee(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := h.emp.Get(r.Context(), c.CompanyID, id)
	if errors.Is(err, employee.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "HR-EXT-014", "Karyawan tidak ditemukan.", nil)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": toExt(e)})
}

// ExtAttendance: rekap kehadiran tanpa koordinat GPS dan skor wajah.
type ExtAttendance struct {
	EmployeeID        uuid.UUID  `json:"employee_id"`
	EmployeeName      string     `json:"employee_name"`
	DepartmentName    string     `json:"department_name"`
	Date              string     `json:"date"`
	ShiftName         string     `json:"shift_name"`
	CheckInAt         *time.Time `json:"check_in_at"`
	CheckInStatus     *string    `json:"check_in_status"`
	LateMinutes       int        `json:"late_minutes"`
	CheckOutAt        *time.Time `json:"check_out_at"`
	CheckOutStatus    *string    `json:"check_out_status"`
	EarlyLeaveMinutes int        `json:"early_leave_minutes"`
	WorkMinutes       int        `json:"work_minutes"`
	LocationName      string     `json:"location_name"`
	Source            string     `json:"source"`
	WFH               bool       `json:"wfh"`
}

func (h *Handler) attendance(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	q := r.URL.Query()
	fields := map[string]string{}
	from, to := dateRange(q, fields, 31)
	page, limit := paging(q, 200, 500)
	f := attendance.RecapFilter{From: from, To: to, Limit: limit, Offset: (page - 1) * limit, EmployeeID: optUUID(q, "employee_id", fields)}
	if len(fields) > 0 {
		badFields(w, fields)
		return
	}
	recs, err := h.att.Recap(r.Context(), c.CompanyID, f)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]ExtAttendance, len(recs))
	for i, x := range recs {
		out[i] = ExtAttendance{x.EmployeeID, x.EmployeeName, x.DepartmentName, x.Date, x.ShiftName, x.CheckInAt, x.CheckInStatus,
			x.LateMinutes, x.CheckOutAt, x.CheckOutStatus, x.EarlyLeaveMinutes, x.WorkMinutes, x.LocationName, x.Source, x.WFH}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out, "page": page, "limit": limit, "has_more": len(out) == limit, "timezone": clock.Jakarta().String()})
}
