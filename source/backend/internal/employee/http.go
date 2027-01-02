package employee

import (
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/table"
)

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
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees", h.list)
		// ESS: data karyawan sendiri, cukup login. Yang bisa diubah sendiri hanya foto dan kontak.
		r.Get("/api/mobile/v1/me/profile", h.myProfile)
		r.Put("/api/mobile/v1/me/photo", h.setMyPhoto)
		r.Put("/api/mobile/v1/me/contact", h.setMyContact)
		r.With(auth.Require("employees", "create")).Post("/api/v1/employees", h.create)
		r.With(auth.Require("employees", "create")).Post("/api/v1/employees/import", h.importCSV)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/export", h.export)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}", h.get)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}", h.update)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/work-anywhere", h.setWorkAnywhere)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/bank", h.setBank)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/tax", h.setTax)
		r.With(auth.Require("employees", "edit")).Delete("/api/v1/employees/{id}/device", h.resetDevice)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/login", h.getLogin)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/login", h.setLogin)
		r.With(auth.Require("employees", "edit"), auth.Require("members", "edit")).Get("/api/v1/employees/login-accounts", h.loginAccounts)
		r.With(auth.Require("employees", "edit"), auth.Require("members", "edit")).Put("/api/v1/employees/{id}/login/account", h.linkLogin)
		r.With(auth.Require("employees", "delete")).Delete("/api/v1/employees/{id}", h.deactivate)
		r.With(auth.Require("employees", "delete")).Post("/api/v1/employees/{id}/activate", h.activate)
		r.With(auth.Require("employees", "delete")).Get("/api/v1/employees/{id}/permanent", h.purgeImpact)
		r.With(auth.Require("employees", "delete")).Delete("/api/v1/employees/{id}/permanent", h.purge)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/contracts", h.listContracts)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/employees/{id}/contracts", h.createContract)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/contracts/{contract_id}/attachment", h.getContractAttachment)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/contracts/{contract_id}/attachment", h.setContractAttachment)
		r.With(auth.Require("employees", "view")).Get("/api/v1/contracts/expiring", h.expiringContracts)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/career", h.listCareer)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/employees/{id}/career", h.createCareer)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	var used *InUseError
	var pending *IASPendingError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.As(err, &used):
		httpx.Error(w, http.StatusConflict, "HR-EMP-009", "Belum bisa dihapus: "+strings.Join(used.Usage, "; ")+". Ganti atau selesaikan dulu di menu Persetujuan.", map[string]any{"usage": used.Usage})
	case errors.As(err, &pending):
		httpx.Error(w, http.StatusFailedDependency, "HR-EMP-010", "Karyawan sudah dinonaktifkan tetapi belum dihapus, karena akses IAS-nya belum tercabut: "+pending.Reason+" Coba hapus lagi setelah itu diperbaiki.", nil)
	case errors.Is(err, ErrPurgeSelf):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-011", "Anda tidak bisa menghapus data karyawan Anda sendiri.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EMP-002", "Karyawan tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-EMP-003", "Nomor karyawan, NIK, atau nomor kontrak sudah dipakai.", nil)
	case errors.Is(err, ErrNotLinked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
	case errors.Is(err, ErrUsernameTaken):
		httpx.Error(w, http.StatusConflict, "HR-EMP-006", "Username sudah dipakai akun lain.", nil)
	case errors.Is(err, ErrLoginLocked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-007", "Akun login ini berperan selain karyawan; ubah lewat menu Anggota.", nil)
	case errors.Is(err, auth.ErrShared):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-022", "Akun ini juga dipakai di perusahaan lain. Hanya pemilik akun, atau admin di semua perusahaan itu, yang bisa mengubahnya.", nil)
	case errors.Is(err, auth.ErrOutranked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-023", "Akun ini punya izin yang tidak Anda miliki.", nil)
	case errors.Is(err, auth.ErrAppAccess):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-008", "Akun ini punya akses IAS atau hak mengatur akses aplikasi; hanya pemegang izin Akses aplikasi yang boleh mengganti sandi atau tautannya.", nil)
	case errors.Is(err, ErrAccountLinked):
		httpx.Error(w, http.StatusConflict, "HR-EMP-012", "Akun itu sudah tertaut ke karyawan lain.", nil)
	case errors.Is(err, ErrInactive):
		httpx.Error(w, http.StatusConflict, "HR-EMP-005", "Karyawan nonaktif tidak bisa dimutasi atau dipromosikan.", nil)
	default:
		slog.Error("employee", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	f := ListFilter{Search: q.Get("search"), Status: q.Get("status"), Page: 1, Limit: 50}
	if raw := q.Get("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Page = n
		}
	}
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Limit = n
		}
	}
	if raw := q.Get("department_id"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.DepartmentID = &id
		}
	}
	res, err := h.svc.List(r.Context(), p.CompanyID, f)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in EmployeeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.Create(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	item, err := h.svc.Get(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) setWorkAnywhere(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in struct {
		WorkAnywhere bool `json:"work_anywhere"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetWorkAnywhere(r.Context(), p.CompanyID, p.AccountID, id, in.WorkAnywhere)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) setBank(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in BankInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetBank(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) resetDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	if err := h.svc.ResetDevice(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in EmployeeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.Update(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	if item.Status == "inactive" {
		h.auth.PushIAS(p.CompanyID, uuid.Nil)
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	if err := h.svc.Deactivate(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	h.auth.PushIAS(p.CompanyID, uuid.Nil)
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listContracts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	items, err := h.svc.ListContracts(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createContract(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in ContractInput
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (PDF kontrak maks 2 MB).", nil)
		return
	}
	item, err := h.svc.CreateContract(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listCareer(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	items, err := h.svc.ListCareer(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createCareer(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in CareerInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateCareer(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

type importInput struct {
	CSV string `json:"csv"`
	// XLSX: isi berkas Excel dalam base64 (alternatif CSV).
	XLSX   string `json:"xlsx"`
	DryRun bool   `json:"dry_run"`
}

func (h *Handler) importCSV(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in importInput
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (maks 4 MB).", nil)
		return
	}
	var rep ImportReport
	var err error
	switch {
	case strings.TrimSpace(in.XLSX) != "":
		data, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(in.XLSX[strings.Index(in.XLSX, ",")+1:]))
		if derr != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "Berkas Excel tidak valid.", map[string]any{"fields": map[string]string{"xlsx": "base64 tidak valid"}})
			return
		}
		rep, err = h.svc.ImportXLSX(r.Context(), p.CompanyID, p.AccountID, data, in.DryRun)
	case strings.TrimSpace(in.CSV) != "":
		rep, err = h.svc.ImportCSV(r.Context(), p.CompanyID, p.AccountID, in.CSV, in.DryRun)
	default:
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "CSV atau berkas Excel wajib diisi.", map[string]any{"fields": map[string]string{"csv": "wajib diisi"}})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rep)
}

func (h *Handler) myProfile(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	ref, err := h.svc.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	e, err := h.svc.Get(r.Context(), p.CompanyID, ref.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	photo, err := h.svc.MyPhoto(r.Context(), p.CompanyID, ref.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, struct {
		Employee
		Photo string `json:"photo"`
	}{e, photo})
}

func (h *Handler) setMyPhoto(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in struct {
		Photo string `json:"photo"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SetMyPhoto(r.Context(), p.CompanyID, p.AccountID, in.Photo); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setMyContact(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ContactInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SetMyContact(r.Context(), p.CompanyID, p.AccountID, in); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func contractIDs(w http.ResponseWriter, r *http.Request) (emp, contract uuid.UUID, ok bool) {
	var err1, err2 error
	emp, err1 = uuid.Parse(chi.URLParam(r, "id"))
	contract, err2 = uuid.Parse(chi.URLParam(r, "contract_id"))
	if err1 != nil || err2 != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan atau kontrak tidak valid.", nil)
		return emp, contract, false
	}
	return emp, contract, true
}

func (h *Handler) getContractAttachment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, cid, ok := contractIDs(w, r)
	if !ok {
		return
	}
	a, err := h.svc.ContractAttachment(r.Context(), p.CompanyID, emp, cid)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"attachment": a})
}

func (h *Handler) setContractAttachment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, cid, ok := contractIDs(w, r)
	if !ok {
		return
	}
	var in struct {
		Attachment string `json:"attachment"`
	}
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (PDF kontrak maks 2 MB).", nil)
		return
	}
	if err := h.svc.SetContractAttachment(r.Context(), p.CompanyID, p.AccountID, emp, cid, in.Attachment); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) expiringContracts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	items, err := h.svc.ExpiringContracts(r.Context(), p.CompanyID, days)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setTax(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in TaxInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	emp, err := h.svc.SetTax(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, emp)
}

// export: GET /api/v1/employees/export?format=csv|xlsx&status=active|inactive (HR-EMP-11).
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	status := q.Get("status")
	if status != "" && status != "active" && status != "inactive" {
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "status tidak valid.", nil)
		return
	}
	rows, err := h.svc.ExportRows(r.Context(), p.CompanyID, status)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := table.Write(w, q.Get("format"), "karyawan.csv", ExportColumns, rows); err != nil {
		writeErr(w, err)
	}
}

func (h *Handler) getLogin(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	li, err := h.svc.GetLogin(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, li)
}

func (h *Handler) setLogin(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in LoginInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	li, err := h.svc.SetLogin(r.Context(), p.CompanyID, p.AccountID, id, p.Can("members", "edit"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	if li.AccountID != nil {
		h.auth.PushIAS(uuid.Nil, *li.AccountID)
	}
	httpx.JSON(w, http.StatusOK, li)
}

func (h *Handler) loginAccounts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.LoginAccounts(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) linkLogin(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in struct {
		AccountID *uuid.UUID `json:"account_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	li, err := h.svc.LinkLogin(r.Context(), p.CompanyID, p.AccountID, id, in.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, li)
}
