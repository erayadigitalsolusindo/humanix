// Command migrate menjalankan migrasi goose yang di-embed memakai DSN pemilik.
// API juga bermigrasi saat start; perintah ini untuk database yang tidak pernah dijalankan API
// (mis. fresh DB atau hasil restore PITR).
//
//	DATABASE_OWNER_URL=postgres://eraya_hr:...@host:5441/eraya_hr?sslmode=disable go run ./cmd/migrate
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"eraya-hr/backend/internal/config"
	"eraya-hr/backend/internal/db"
)

func main() {
	// Env eksplisit menang; bila kosong, baca .env seperti cmd lain.
	dsn := os.Getenv("DATABASE_OWNER_URL")
	if dsn == "" {
		if cfg, err := config.Load(); err == nil {
			dsn = cfg.OwnerURL
		}
	}
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_OWNER_URL is required")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := db.Migrate(ctx, dsn); err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrate ok")
}
