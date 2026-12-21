// Package httpx membangun router HTTP, middleware bersama, dan format respons.
package httpx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Pinger dipenuhi oleh *pgxpool.Pool.
type Pinger interface{ Ping(context.Context) error }

// NewRouter memasang middleware dasar, /healthz, lalu semua mount rute.
func NewRouter(db Pinger, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		status, body := http.StatusOK, map[string]string{"status": "ok"}
		if err := db.Ping(ctx); err != nil {
			status, body = http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"}
		}
		JSON(w, status, body)
	})
	for _, m := range mounts {
		m(r)
	}
	return r
}

// Ready memasang /readyz: 200 hanya bila semua cek lulus. Body publik tidak menyebut
// dependensi yang gagal; penyebabnya masuk ke log.
func Ready(checks map[string]func(context.Context) error) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
			ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
			defer cancel()
			status, body := http.StatusOK, map[string]string{"status": "ready"}
			for name, check := range checks {
				if err := check(ctx); err != nil {
					slog.Error("readyz", "check", name, "err", err)
					status, body = http.StatusServiceUnavailable, map[string]string{"status": "not_ready"}
				}
			}
			JSON(w, status, body)
		})
	}
}

// ErrorBody adalah isi field "error" pada respons galat.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// JSON menulis v sebagai JSON dengan status tertentu.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Error menulis amplop galat seragam: {"error":{"code","message","details"}}.
func Error(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	JSON(w, status, errorEnvelope{Error: ErrorBody{Code: code, Message: message, Details: details}})
}

const maxBody = 1 << 20 // 1 MB

// Decode membaca body JSON (maks 1 MB, field asing ditolak supaya salah ketik cepat ketahuan).
func Decode(r *http.Request, dst any) error { return decode(r, dst, maxBody) }

// DecodeLarge seperti Decode tetapi maks 4 MB, untuk body berisi beberapa foto (data URL).
func DecodeLarge(r *http.Request, dst any) error { return decode(r, dst, 4<<20) }

func decode(r *http.Request, dst any, limit int64) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errSingleObject
	}
	return nil
}

var errSingleObject = &decodeError{"body harus berisi satu objek JSON"}

type decodeError struct{ msg string }

func (e *decodeError) Error() string { return e.msg }
