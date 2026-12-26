// Package config membaca konfigurasi dari environment. File .env (dicari ke atas
// dari direktori kerja) mengisi yang kosong; env asli selalu menang.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr        string // alamat listen, mis. :8084
	DatabaseURL     string // DSN runtime, role eraya_hr_app (non-owner, RLS berlaku)
	OwnerURL        string // DSN migrasi, role eraya_hr (pemilik skema)
	RedisURL        string
	LogLevel        string
	SecretKey       []byte // 32 byte: tanda tangan token akses
	WebBaseURL      string
	IASWebURL       string // alamat web IAS untuk kartu portal; kosong = belum diatur
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	SSO             SSOConfig

	// Server OIDC untuk IAS; bersama IASWebURL. Salah satu kosong = fitur mati (diperiksa di auth.NewOIDC).
	IASSSOClientSecret string
	OIDCSigningKey     string

	// Bot HR di EraChat: alamat web EraChat dan secret bot (sama dengan BOTS di EraChat). Keduanya kosong = fitur mati.
	EraChatURL       string
	EraChatBotSecret string
}

// SSOConfig konfigurasi Eraya SSO (OIDC authorization code + PKCE).
type SSOConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// Load membaca .env (bila ada) lalu environment. Nilai wajib yang kosong = galat.
func Load() (Config, error) {
	if p := findUp(".env"); p != "" {
		_ = godotenv.Load(p) // tidak menimpa env yang sudah ada
	}
	c := Config{
		HTTPAddr:        get("HTTP_ADDR", ":8084"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		OwnerURL:        os.Getenv("DATABASE_OWNER_URL"),
		RedisURL:        get("REDIS_URL", "redis://localhost:6391/0"),
		LogLevel:        get("LOG_LEVEL", "info"),
		WebBaseURL:      get("WEB_BASE_URL", "http://127.0.0.1:5204"),
		IASWebURL:       os.Getenv("IAS_WEB_URL"),
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 30 * 24 * time.Hour,
		SSO: SSOConfig{
			Issuer:       os.Getenv("SSO_ISSUER"),
			ClientID:     os.Getenv("SSO_CLIENT_ID"),
			ClientSecret: os.Getenv("SSO_CLIENT_SECRET"),
			RedirectURI:  os.Getenv("SSO_REDIRECT_URI"),
		},
		IASSSOClientSecret: os.Getenv("IAS_SSO_CLIENT_SECRET"),
		OIDCSigningKey:     os.Getenv("OIDC_SIGNING_KEY"),
		EraChatURL:         strings.TrimRight(os.Getenv("ERACHAT_URL"), "/"),
		EraChatBotSecret:   os.Getenv("ERACHAT_BOT_SECRET"),
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("SECRET_KEY"))
	if err != nil || len(key) != 32 {
		return c, fmt.Errorf("SECRET_KEY must be 32 bytes, base64 (openssl rand -base64 32)")
	}
	c.SecretKey = key
	if c.DatabaseURL == "" || c.OwnerURL == "" {
		return c, fmt.Errorf("DATABASE_URL and DATABASE_OWNER_URL are required")
	}
	if (c.EraChatURL == "") != (c.EraChatBotSecret == "") {
		return c, fmt.Errorf("ERACHAT_URL and ERACHAT_BOT_SECRET must be set together")
	}
	if u := c.EraChatURL; u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return c, fmt.Errorf("ERACHAT_URL must start with http:// or https://")
	}
	if u := c.IASWebURL; u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return c, fmt.Errorf("IAS_WEB_URL must start with http:// or https://")
	}
	return c, nil
}

// IASAPIURL: alamat API IAS untuk membuat perusahaan; kosong bila IAS_WEB_URL belum diatur. Web IAS meneruskan /api ke server API-nya.
func (c Config) IASAPIURL() string {
	if c.IASWebURL == "" {
		return ""
	}
	return get("IAS_BASE_URL", c.IASWebURL)
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func findUp(name string) string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
