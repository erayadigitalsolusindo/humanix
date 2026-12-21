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

// WebhookHandler menerima event dari IAS (journal.posted/journal.reversed/ping) untuk memperbarui status payroll.
// Idempotensi memakai X-Siak-Delivery yang disimpan di tabel webhook_inbox.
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
	delivery := strings.TrimSpace(r.Header.Get("X-Siak-Delivery"))
	if event == "ping" {
		slog.Info("payroll webhook", "event", event, "delivery", delivery)
		httpx.JSON(w, http.StatusOK, map[string]any{"received": true, "event": "ping"})
		return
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
	if delivery == "" {
		// Tetap idempoten bila header pengiriman tidak ada: pakai sidik isi body.
		sum := sha256.Sum256(body)
		delivery = "body:" + hex.EncodeToString(sum[:16])
	}
	dup, err := h.svc.processWebhook(r.Context(), delivery, event, p.Detail.Ref, p.Detail.Number, status)
	if err != nil {
		slog.Error("payroll webhook", "err", err, "event", event, "ref", p.Detail.Ref, "delivery", delivery)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Gagal memproses webhook.", nil)
		return
	}
	if dup {
		slog.Info("payroll webhook duplikat diabaikan", "event", event, "ref", p.Detail.Ref, "delivery", delivery)
		httpx.JSON(w, http.StatusOK, map[string]any{"received": true, "duplicate": true})
		return
	}
	slog.Info("payroll webhook", "event", event, "ref", p.Detail.Ref, "status", status, "delivery", delivery)
	httpx.JSON(w, http.StatusOK, map[string]any{"received": true})
}

// processWebhook mencatat delivery di webhook_inbox lalu memperbarui run berdasarkan ias_ref dalam satu transaksi.
// Memakai koneksi pemilik karena webhook lintas perusahaan (tanpa token). Bila pemrosesan gagal, transaksi batal
// sehingga percobaan ulang dari IAS tetap diproses.
func (s *Service) processWebhook(ctx context.Context, delivery, event, ref, number, status string) (duplicate bool, err error) {
	if s.owner == nil {
		return false, ErrNotConfigured
	}
	tx, err := s.owner.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO webhook_inbox (delivery_id, event, ref, processed_at)
		VALUES ($1,$2,$3,now()) ON CONFLICT (delivery_id) DO NOTHING`, delivery, event, ref)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return true, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET ias_status=$1, ias_number=COALESCE(NULLIF($2,''), ias_number), updated_at=now()
		WHERE ias_ref=$3 AND ias_status IN ('draft','posted','reversed')`, status, number, ref); err != nil {
		return false, err
	}
	// Jurnal honorarium bukan pegawai (ref HONOR/...).
	if _, err := tx.Exec(ctx, `UPDATE honorarium_payments SET ias_status=$1
		WHERE ias_ref=$2 AND ias_status IN ('draft','posted','reversed')`, status, ref); err != nil {
		return false, err
	}
	// Jurnal kas kecil (ref KASKECIL/...).
	if _, err := tx.Exec(ctx, `UPDATE petty_cash_transactions SET ias_status=$1
		WHERE ias_ref=$2 AND ias_status IN ('draft','posted','reversed')`, status, ref); err != nil {
		return false, err
	}
	// Jurnal balik pembatalan payroll (ref .../BATAL).
	if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET reversal_ias_status=$1, updated_at=now()
		WHERE reversal_ias_ref=$2 AND reversal_ias_status IN ('draft','posted','reversed')`, status, ref); err != nil {
		return false, err
	}
	// Simpan inbox maksimal 30 hari.
	_, _ = tx.Exec(ctx, `DELETE FROM webhook_inbox WHERE received_at < now() - interval '30 days'`)
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}
