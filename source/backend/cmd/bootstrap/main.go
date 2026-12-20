// Command bootstrap membuat akun pemilik pertama + organisasi + perusahaan + peran sistem.
// Jalankan sekali per instalasi setelah database siap:
//
//	go run ./cmd/bootstrap -email owner@contoh.id -password 'Rahasia123!' -name 'Pemilik' -org 'Yayasan Contoh' -company 'RS Contoh'
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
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
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bootstrap gagal:", err)
	os.Exit(1)
}
