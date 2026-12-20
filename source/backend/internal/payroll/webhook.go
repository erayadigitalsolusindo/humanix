package payroll

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"eraya-hr/backend/internal/platform/httpx"
)

// WebhookHandler menerima event dari IAS (journal.posted/journal.reversed) untuk memperbarui status payroll.
type WebhookHandler struct {
	svc    *Service
	secret string
}

func NewWebhookHandler(svc *Service, secret string) *WebhookHandler {
	return &WebhookHandler{svc: svc, secret: secret}
}

func (h *WebhookHandler) Routes(r chi.Router) {
	r.Post("/api/integrations/ias/webhook", h.receive)
}

// VerifyWebhookSignature memeriksa header `X-Siak-Signature: t=<unix>,v1=<hex>` = HMAC-SHA256(secret, t+"."+rawBody).
func VerifyWebhookSignature(secret, header string, body []byte, now time.Time) bool {
	if secret == "" || header == "" {
		return false
	}
	var ts, v1 string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			ts = kv[1]
		case "v1":
			v1 = kv[1]
		}
	}
	if ts == "" || v1 == "" {
		return false
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	diff := now.Unix() - sec
	if diff < 0 {
		diff = -diff
	}
	if diff > 300 {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	expected := hex.EncodeToString(m.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(v1)), []byte(expected))
}

type webhookPayload struct {
	Event  string `json:"event"`
	Detail struct {
		ID     string `json:"id"`
		Ref    string `json:"ref"`
		Source string `json:"source"`
		Number string `json:"number"`
		Status string `json:"status"`
	} `json:"detail"`
}

func (h *WebhookHandler) receive(w http.ResponseWriter, r *http.Request) {
	if h.secret == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "HR-IAS-004", "Secret webhook IAS belum diatur di server.", nil)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body tidak valid.", nil)
		return
	}
	if !VerifyWebhookSignature(h.secret, r.Header.Get("X-Siak-Signature"), body, time.Now()) {
		httpx.Error(w, http.StatusUnauthorized, "HR-IAS-005", "Tanda tangan webhook tidak valid.", nil)
		return
	}
	var p webhookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body tidak valid.", nil)
		return
	}
	event := p.Event
	if event == "" {
		event = r.Header.Get("X-Siak-Event")
	}
	if p.Detail.Source != "eraya_hr" || p.Detail.Ref == "" {
		httpx.JSON(w, http.StatusOK, map[string]any{"received": true, "ignored": true})
		return
	}
	var status string
	switch event {
	case "journal.posted":
		status = "posted"
	case "journal.reversed":
		status = "reversed"
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"received": true, "ignored": true})
		return
	}
	if err := h.svc.applyWebhook(r.Context(), status, p.Detail.Ref, p.Detail.Number); err != nil {
		slog.Error("payroll webhook", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Gagal memproses webhook.", nil)
		return
	}
	slog.Info("payroll webhook", "event", event, "ref", p.Detail.Ref, "status", status, "delivery", r.Header.Get("X-Siak-Delivery"))
	httpx.JSON(w, http.StatusOK, map[string]any{"received": true})
}

// applyWebhook memperbarui run berdasarkan ias_ref. Memakai koneksi pemilik karena webhook lintas perusahaan (tanpa token).
func (s *Service) applyWebhook(ctx context.Context, status, ref, number string) error {
	if s.owner == nil {
		return ErrNotConfigured
	}
	_, err := s.owner.Exec(ctx, `UPDATE payroll_runs SET ias_status=$1, ias_number=COALESCE(NULLIF($2,''), ias_number), updated_at=now()
		WHERE ias_ref=$3 AND ias_status IN ('draft','posted','reversed')`, status, number, ref)
	return err
}
