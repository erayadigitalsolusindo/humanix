// Package notify mengirim email lewat SMTP (env SMTP_ADDR + MAIL_FROM).
// Bila SMTP_ADDR kosong, pengiriman dinonaktifkan (no-op) tanpa membuat aksi pemanggil gagal.
package notify

import (
	"context"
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
}

// NewMailer membaca SMTP_ADDR dan MAIL_FROM dari environment.
func NewMailer() *Mailer {
	from := strings.TrimSpace(os.Getenv("MAIL_FROM"))
	if from == "" {
		from = "Eraya HR <noreply@localhost>"
	}
	return &Mailer{addr: strings.TrimSpace(os.Getenv("SMTP_ADDR")), from: from}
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
	c, err := smtp.NewClient(conn, m.addr)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return err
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
