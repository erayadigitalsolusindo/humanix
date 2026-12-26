// Command api menjalankan server HTTP Eraya HR.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/announcement"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/asset"
	"eraya-hr/backend/internal/attendance"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/brand"
	"eraya-hr/backend/internal/config"
	"eraya-hr/backend/internal/dashboard"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/extapi"
	"eraya-hr/backend/internal/integration/erachat"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/kpi"
	"eraya-hr/backend/internal/leave"
	"eraya-hr/backend/internal/notification"
	"eraya-hr/backend/internal/notify"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/payroll"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/recruitment"
	"eraya-hr/backend/internal/tracker"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.LogLevel))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.Migrate(ctx, cfg.OwnerURL); err != nil {
		alert(os.Getenv("ALERT_WEBHOOK_URL"), "Eraya HR API gagal start: migrasi gagal: "+err.Error())
		return err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	ropt, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	rdb := redis.NewClient(ropt)
	defer rdb.Close()

	authSvc := auth.New(pool, cfg.SecretKey, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	ssoSvc := auth.NewSSO(auth.SSOConfig{
		Issuer:       cfg.SSO.Issuer,
		ClientID:     cfg.SSO.ClientID,
		ClientSecret: cfg.SSO.ClientSecret,
		RedirectURI:  cfg.SSO.RedirectURI,
	}, cfg.WebBaseURL)
	authH := auth.NewHandler(authSvc, ssoSvc)
	oidcH, err := auth.NewOIDC(authSvc, rdb, auth.OIDCConfig{
		WebBaseURL:   cfg.WebBaseURL,
		IASWebURL:    cfg.IASWebURL,
		ClientSecret: cfg.IASSSOClientSecret,
		SigningKey:   cfg.OIDCSigningKey,
	})
	if err != nil {
		return err
	}
	slog.Info("oidc server for IAS", "enabled", oidcH.Enabled())
	dirSvc := directory.New(pool)
	mailer := notify.NewMailer()
	mailer.AppName = func(ctx context.Context) string { return brand.Name(ctx, pool) }
	dirSvc.SetInviteMailer(mailer.Send, mailer.Enabled(), cfg.WebBaseURL)
	dirH := directory.NewHandler(dirSvc, authSvc)
	iasEnv := ias.Config{
		BaseURL: os.Getenv("IAS_BASE_URL"),
		KeyID:   os.Getenv("IAS_API_KEY_ID"),
		Secret:  os.Getenv("IAS_API_SECRET"),
	}
	iasClient := ias.New(iasEnv)
	iasStore := ias.NewStore(pool, cfg.SecretKey, iasEnv)
	iasSync := ias.NewSyncer(pool, iasStore, cfg.WebBaseURL)
	iasSync.EnableCompanies(cfg.IASAPIURL(), cfg.IASSSOClientSecret)
	authSvc.SetIASPush(iasSync.Run)
	dirSvc.SetIASCompanies(iasSync.CompaniesEnabled())
	dirH.SetIASBrand(iasSync)
	iasH := ias.NewHandler(iasClient, iasStore, authSvc)
	orgSvc := org.New(pool)
	orgH := org.NewHandler(orgSvc, authSvc)
	empSvc := employee.New(pool)
	empH := employee.NewHandler(empSvc, authSvc)
	erachatH := erachat.NewHandler(erachat.New(pool, empSvc, cfg.EraChatURL, cfg.EraChatBotSecret, cfg.WebBaseURL), authSvc)
	attSvc := attendance.New(pool, orgSvc, empSvc)
	attSvc.SetFaceKey(cfg.SecretKey)
	attH := attendance.NewHandler(attSvc, authSvc)
	authSvc.SetEmailVerifier(rdb, mailer)
	authSvc.SetWebBaseURL(cfg.WebBaseURL)
	authSvc.SetIASOn(cfg.IASWebURL != "" || iasEnv.BaseURL != "")
	authSvc.SetIASWebURL(cfg.IASWebURL, oidcH.Enabled())
	leaveSvc := leave.New(pool, empSvc)
	leaveSvc.SetMailer(mailer)
	leaveH := leave.NewHandler(leaveSvc, authSvc)
	trackerSvc := tracker.New(pool)
	trackerH := tracker.NewHandler(trackerSvc, authSvc, empSvc)
	approvalH := approval.NewHandler(approval.New(pool), authSvc)
	notificationH := notification.NewHandler(notification.New(pool), authSvc)
	announcementH := announcement.NewHandler(announcement.New(pool), authSvc)
	assetH := asset.NewHandler(asset.New(pool), authSvc)
	kpiH := kpi.NewHandler(kpi.New(pool), authSvc, empSvc)
	recruitmentH := recruitment.NewHandler(recruitment.New(pool, empSvc), authSvc)
	extH := extapi.NewHandler(extapi.New(pool, cfg.SecretKey), rdb, authSvc, empSvc, attSvc, orgSvc, leaveSvc)
	dashH := dashboard.NewHandler(attSvc, leaveSvc, empSvc, authSvc)
	// Koneksi pemilik hanya untuk webhook IAS (tanpa token/tenant); gagal tidak menghentikan API.
	var ownerPool *pgxpool.Pool
	if p, err := db.Connect(ctx, cfg.OwnerURL); err == nil {
		ownerPool = p
		defer p.Close()
	} else {
		slog.Warn("owner pool tidak tersedia untuk webhook IAS", "err", err)
	}
	payrollSvc := payroll.New(pool, empSvc, iasClient, iasStore, ownerPool)
	payrollSvc.SetMailer(mailer)
	payrollH := payroll.NewHandler(payrollSvc, authSvc)
	payrollWebhookH := payroll.NewWebhookHandler(payrollSvc, os.Getenv("IAS_WEBHOOK_SECRET"))

	ready := httpx.Ready(map[string]func(context.Context) error{
		"db":         pool.Ping,
		"redis":      func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		"migrations": func(ctx context.Context) error { return db.MigrationsCurrent(ctx, pool) },
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpx.NewRouter(pool, append([]func(chi.Router){authH.Routes, oidcH.Routes, dirH.Routes, iasH.Routes, orgH.Routes, empH.Routes, erachatH.Routes, attH.Routes, leaveH.Routes, dashH.Routes, payrollH.Routes, payrollWebhookH.Routes, trackerH.Routes, approvalH.Routes, notificationH.Routes, announcementH.Routes, assetH.Routes, kpiH.Routes, recruitmentH.Routes, extH.Routes, ready}, sRoutes(pool, authSvc, empSvc)...)...),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("api listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// alert mengirim pesan singkat ke webhook opsional (Slack/Discord/Mattermost: {"text":...}); best effort.
func alert(url, text string) {
	if url == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"text": text})
	c := http.Client{Timeout: 5 * time.Second}
	if r, err := c.Post(url, "application/json", bytes.NewReader(body)); err == nil {
		r.Body.Close()
	}
}
