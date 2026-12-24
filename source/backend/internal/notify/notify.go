// Package notify mengirim email lewat SMTP: SMTP_HOST + SMTP_PORT (atau SMTP_ADDR host:port),
// SMTP_USER/SMTP_PASS opsional (AUTH PLAIN setelah STARTTLS), pengirim SMTP_FROM (atau MAIL_FROM).
// Bila alamat server kosong, pengiriman dinonaktifkan (no-op) tanpa membuat aksi pemanggil gagal.
package notify

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// ErrDisabled dikembalikan bila SMTP belum dikonfigurasi.
var ErrDisabled = errors.New("SMTP belum dikonfigurasi")

type Mailer struct {
	addr string
	from string
	user string
	pass string

	// AppName: nama whitelabel; nil = nama bawaan. Teks email di semua modul menulis "Eraya HR" dan diganti di Send.
	AppName func(context.Context) string
}

// NewMailer membaca konfigurasi SMTP dari environment (lihat komentar paket).
func NewMailer() *Mailer {
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	from := env("SMTP_FROM")
	if from == "" {
		from = env("MAIL_FROM")
	}
	if from == "" {
		from = "Eraya HR <noreply@localhost>"
	}
	addr := env("SMTP_ADDR")
	if h := env("SMTP_HOST"); h != "" {
		port := env("SMTP_PORT")
		if port == "" {
			port = "587"
		}
		addr = net.JoinHostPort(h, port)
	}
	return &Mailer{addr: addr, from: strings.Trim(from, `"`), user: env("SMTP_USER"), pass: os.Getenv("SMTP_PASS")}
}

func (m *Mailer) Enabled() bool { return m != nil && m.addr != "" }

func (m *Mailer) fromParts() (name, address string) {
	if a, err := mail.ParseAddress(m.from); err == nil {
		return a.Name, a.Address
	}
	return "", "noreply@localhost"
}

// Send mengirim satu email teks biasa. Konteks membatasi waktu koneksi dan transaksi SMTP.
func (m *Mailer) Send(ctx context.Context, to, subject, body string) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return errors.New("alamat tujuan kosong")
	}
	fromName, fromAddr := m.fromParts()
	if m.AppName != nil {
		name := m.AppName(ctx)
		for _, s := range []*string{&fromName, &subject, &body} {
			*s = strings.ReplaceAll(*s, "Eraya HR", name)
		}
	}
	msg := buildMessage(fromName, fromAddr, to, subject, body)
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Second)
	}
	d := net.Dialer{Deadline: deadline}
	conn, err := d.DialContext(ctx, "tcp", m.addr)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(deadline)
	host, _, _ := net.SplitHostPort(m.addr)
	c, err := smtp.NewClient(conn, host) // nama host (tanpa port) harus sama dengan host PlainAuth
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	// shortcut: hanya STARTTLS (port 587/25); TLS langsung port 465 belum didukung.
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if m.user != "" {
		// PlainAuth menolak kirim sandi tanpa TLS kecuali ke localhost.
		if err := c.Auth(smtp.PlainAuth("", m.user, m.pass, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(fromAddr); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// SendBestEffort mengirim email tanpa menggagalkan aksi utama; kegagalan hanya dicatat di log.
func (m *Mailer) SendBestEffort(to, subject, body string) {
	if !m.Enabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.Send(ctx, to, subject, body); err != nil {
			slog.Warn("notify email gagal", "err", err)
			return
		}
		slog.Info("notify email terkirim", "to", to, "subject", subject)
	}()
}

func buildMessage(fromName, fromAddr, to, subject, body string) string {
	from := fromAddr
	if fromName != "" {
		from = (&mail.Address{Name: fromName, Address: fromAddr}).String()
	}
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + sanitizeHeader(subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
	}
	return strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
}

func sanitizeHeader(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(s))
}
