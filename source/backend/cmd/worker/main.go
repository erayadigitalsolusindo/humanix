// Command worker menjalankan job latar Eraya HR per perusahaan: presensi pulang otomatis (tiap 5 menit),
// pengiriman ulang akses, logout, dan whitelabel yang belum diterima IAS (tiap 5 menit),
// daftar karyawan aktif (tiap 5 menit) dan notifikasi baru (tiap 10 detik) ke EraChat, bila diaktifkan,
// pengingat kontrak berakhir lewat email dan carry-over sisa cuti (sepanjang Januari) sekali per hari WIB.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/attendance"
	"eraya-hr/backend/internal/brand"
	"eraya-hr/backend/internal/config"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/integration/erachat"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/leave"
	"eraya-hr/backend/internal/notify"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("worker config", "err", err)
		os.Exit(1)
	}
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.LogLevel))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("worker db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	w := newWorker(pool)
	w.mailer.AppName = func(ctx context.Context) string { return brand.Name(ctx, pool) }
	w.ias = ias.NewSyncer(pool, ias.NewStore(pool, cfg.SecretKey, ias.Config{
		BaseURL: os.Getenv("IAS_BASE_URL"),
		KeyID:   os.Getenv("IAS_API_KEY_ID"),
		Secret:  os.Getenv("IAS_API_SECRET"),
	}), cfg.WebBaseURL)
	w.erachat = erachat.New(pool, w.emp, cfg.EraChatURL, cfg.EraChatBotSecret, cfg.WebBaseURL)
	w.ias.EnableCompanies(cfg.IASAPIURL(), cfg.IASSSOClientSecret)

	slog.Info("worker started")
	if w.erachat.Enabled() {
		go w.runChat(ctx)
	}
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		w.tick(ctx, clock.Now())
		w.ias.RunBrand(ctx)
		select {
		case <-ctx.Done():
			slog.Info("worker stopped")
			return
		case <-t.C:
		}
	}
}

type worker struct {
	pool    *pgxpool.Pool
	att     *attendance.Service
	emp     *employee.Service
	leave   *leave.Service
	mailer  *notify.Mailer
	ias     *ias.Syncer
	erachat *erachat.Service
	lastDay string // tanggal WIB job harian terakhir dijalankan
}

func newWorker(pool *pgxpool.Pool) *worker {
	emp := employee.New(pool)
	return &worker{pool: pool, att: attendance.New(pool, org.New(pool), emp), emp: emp, leave: leave.New(pool, emp), mailer: notify.NewMailer()}
}

// runChat meneruskan notifikasi ke EraChat; terpisah dari tick supaya cepat sampai dan tidak menunggu job lain.
func (w *worker) runChat(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		ids, err := w.companies(ctx)
		if err != nil {
			slog.Error("erachat companies", "err", err)
		}
		for _, id := range ids {
			if _, err := w.erachat.SendNotifications(ctx, id); err != nil {
				slog.Error("erachat notifications", "company_id", id, "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// companies: tabel direktori (tanpa RLS), dibaca untuk menjalankan job per tenant.
func (w *worker) companies(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := w.pool.Query(ctx, `SELECT id FROM companies ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// tick menjalankan semua job untuk semua perusahaan; galat satu perusahaan tidak menghentikan yang lain.
func (w *worker) tick(ctx context.Context, now time.Time) {
	ids, err := w.companies(ctx)
	if err != nil {
		slog.Error("worker companies", "err", err)
		return
	}
	day := now.In(clock.Jakarta()).Format("2006-01-02")
	daily := day != w.lastDay
	w.lastDay = day
	for _, id := range ids {
		if n, err := w.att.AutoCheckout(ctx, id, now); err != nil {
			slog.Error("auto checkout", "company_id", id, "err", err)
		} else if n > 0 {
			slog.Info("auto checkout", "company_id", id, "closed", n)
		}
		w.ias.Run(ctx, id, uuid.Nil)
		if w.erachat != nil && w.erachat.Enabled() {
			if err := w.erachat.Sync(ctx, id); err != nil {
				slog.Error("erachat sync", "company_id", id, "err", err)
			}
		}
		if !daily {
			continue
		}
		if n, err := w.att.PurgeTrackingPoints(ctx, id); err != nil {
			slog.Error("purge tracking points", "company_id", id, "err", err)
		} else if n > 0 {
			slog.Info("purge tracking points", "company_id", id, "rows", n)
		}
		// Carry-over dihitung ulang tiap hari di Januari agar koreksi cuti tahun lalu yang terlambat ikut terbawa.
		if local := now.In(clock.Jakarta()); local.Month() == time.January {
			if n, err := w.leave.ProcessCarryOver(ctx, id, nil, local.Year()-1); err != nil {
				slog.Error("leave carry over", "company_id", id, "err", err)
			} else if n > 0 {
				slog.Info("leave carry over", "company_id", id, "rows", n)
			}
		}
		if w.mailer.Enabled() {
			if n, err := w.emp.SendContractReminders(ctx, id, now, w.mailer.Send); err != nil {
				slog.Error("contract reminders", "company_id", id, "err", err)
			} else if n > 0 {
				slog.Info("contract reminders", "company_id", id, "contracts", n)
			}
		}
	}
}
