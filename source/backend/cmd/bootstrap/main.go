// Command bootstrap membuat akun pemilik pertama + organisasi + perusahaan + peran sistem.
// Jalankan sekali per instalasi setelah database siap:
//
//	go run ./cmd/bootstrap -email owner@contoh.id -password 'Rahasia123!' -name 'Pemilik' -org 'Yayasan Contoh' -company 'RS Contoh'
//
// Pemilik lupa kata sandi (tanpa migrasi; sandi baru dibaca dari stdin; tanpa -email = tampilkan email pemilik):
//
//	printf '%s' "$PW" | go run ./cmd/bootstrap -reset-owner -email owner@contoh.id
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"eraya-hr/backend/internal/config"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
)

func main() {
	email := flag.String("email", "", "email pemilik")
	password := flag.String("password", "", "kata sandi (minimal 8 karakter)")
	name := flag.String("name", "", "nama pemilik")
	org := flag.String("org", "", "nama organisasi (bawaan: nama perusahaan)")
	company := flag.String("company", "", "nama perusahaan")
	reset := flag.Bool("reset-owner", false, "ganti kata sandi pemilik; sandi baru dari stdin")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if *reset {
		if err := resetOwner(ctx, cfg.DatabaseURL, *email); err != nil {
			fail(err)
		}
		return
	}
	if err := db.Migrate(ctx, cfg.OwnerURL); err != nil {
		fail(err)
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		fail(err)
	}
	defer pool.Close()

	svc := directory.New(pool)
	co, err := svc.Bootstrap(ctx, directory.BootstrapInput{
		Email:        *email,
		Password:     *password,
		Name:         *name,
		Organization: *org,
		Company:      *company,
	})
	if err != nil {
		fail(err)
	}
	fmt.Printf("bootstrap ok: account=%s company_id=%s company=%s\n", *email, co.ID, co.Name)
}

func resetOwner(ctx context.Context, dsn, email string) error {
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := directory.New(pool)
	if email == "" {
		list, err := svc.OwnerEmails(ctx)
		if err != nil {
			return err
		}
		fmt.Println("Akun pemilik:\n" + strings.Join(list, "\n"))
		return nil
	}
	pw, err := io.ReadAll(io.LimitReader(os.Stdin, 1024))
	if err != nil {
		return err
	}
	if err := svc.ResetOwnerPassword(ctx, email, strings.TrimRight(string(pw), "\r\n")); err != nil {
		return err
	}
	fmt.Println("Kata sandi pemilik sudah diganti; semua sesi lamanya dikeluarkan.")
	return nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bootstrap gagal:", err)
	os.Exit(1)
}
