package org

import (
	"context"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

// NormalizeIPs memvalidasi daftar IP/CIDR (HR-ATT-15); IP tunggal disimpan sebagai /32 atau /128.
func NormalizeIPs(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(v, "/") {
			pp, err := netip.ParsePrefix(v)
			if err != nil {
				return nil, &InputError{Fields: map[string]string{"allowed_ips": "IP/CIDR tidak valid: " + v}}
			}
			p = pp.Masked()
		} else {
			a, err := netip.ParseAddr(v)
			if err != nil {
				return nil, &InputError{Fields: map[string]string{"allowed_ips": "IP tidak valid: " + v}}
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		if !seen[p.String()] {
			seen[p.String()] = true
			out = append(out, p.String())
		}
	}
	if len(out) > 50 {
		return nil, &InputError{Fields: map[string]string{"allowed_ips": "maksimal 50 entri"}}
	}
	return out, nil
}

// IPAllowed: daftar kosong = semua IP boleh.
func IPAllowed(ip string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, s := range allowed {
		if p, err := netip.ParsePrefix(s); err == nil && p.Contains(a) {
			return true
		}
	}
	return false
}

func (s *Service) SetLocationIPs(ctx context.Context, companyID, accountID, id uuid.UUID, ips []string) ([]string, error) {
	norm, err := NormalizeIPs(ips)
	if err != nil {
		return nil, err
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE attendance_locations SET allowed_ips=$3 WHERE company_id=$1 AND id=$2`, companyID, id, norm)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.attendance_location.allowed_ips", "attendance_location", id.String(), map[string]any{"allowed_ips": norm})
	})
	return norm, err
}

func (h *Handler) setLocationIPs(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id lokasi tidak valid.", nil)
		return
	}
	var in struct {
		AllowedIPs []string `json:"allowed_ips"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	ips, err := h.svc.SetLocationIPs(r.Context(), p.CompanyID, p.AccountID, id, in.AllowedIPs)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "allowed_ips": ips})
}
