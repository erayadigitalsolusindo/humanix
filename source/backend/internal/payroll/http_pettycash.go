package payroll

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
)

func (h *Handler) listPettyCashAccounts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListPettyCashAccounts(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createPettyCashAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in PettyCashAccountInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreatePettyCashAccount(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listPettyCashTxns(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	var acctID *uuid.UUID
	if raw := strings.TrimSpace(q.Get("account_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id akun kas kecil tidak valid.", nil)
			return
		}
		acctID = &id
	}
	items, err := h.svc.ListPettyCashTxns(r.Context(), p.CompanyID, acctID, q.Get("from"), q.Get("to"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createPettyCashTxn(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id akun kas kecil tidak valid.", nil)
		return
	}
	var in PettyCashTxnInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreatePettyCashTxn(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) bankTransfer(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id payroll run tidak valid.", nil)
		return
	}
	res, err := h.svc.BankTransfer(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "csv" || format == "xlsx" {
		writeTable(w, format, "transfer-bank-"+res.RunNo+".csv",
			[]string{"no", "bank", "account_no", "account_name", "amount", "remark"}, bankTransferRows(res))
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) pettyCashToIAS(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	item, err := h.svc.PostPettyCashToIAS(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}
