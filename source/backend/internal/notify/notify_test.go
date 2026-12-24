package notify

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeSMTP menerima satu email minimal (EHLO/MAIL/RCPT/DATA/QUIT) dan mengembalikan isi DATA.
func fakeSMTP(t *testing.T) (addr string, got chan string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dataCh := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		w("220 test ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250 test")
			case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
				w("250 OK")
			case cmd == "DATA":
				w("354 End data with <CR><LF>.<CR><LF>")
				var sb strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if strings.TrimRight(l, "\r\n") == "." {
						break
					}
					sb.WriteString(l)
				}
				dataCh <- sb.String()
				w("250 OK")
			case cmd == "QUIT":
				w("221 Bye")
				return
			default:
				w("250 OK")
			}
		}
	}()
	return ln.Addr().String(), dataCh, func() { _ = ln.Close() }
}

func TestSendEmail(t *testing.T) {
	addr, got, stop := fakeSMTP(t)
	defer stop()
	m := &Mailer{addr: addr, from: "Eraya HR <noreply@contoh.id>", AppName: func(context.Context) string { return "RS Contoh" }}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Send(ctx, "karyawan@contoh.id", "Status cuti", "Halo Karyawan,\nCuti disetujui.\n— Eraya HR"); err != nil {
		t.Fatalf("kirim gagal: %v", err)
	}
	select {
	case msg := <-got:
		for _, want := range []string{"To: karyawan@contoh.id", "Subject: Status cuti", "Cuti disetujui.", "— RS Contoh", "From: \"RS Contoh\" <noreply@contoh.id>"} {
			if !strings.Contains(msg, want) {
				t.Errorf("email tidak memuat %q:\n%s", want, msg)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server SMTP uji tidak menerima data email")
	}
}

func TestDisabledWithoutSMTPAddr(t *testing.T) {
	m := &Mailer{from: "a@b.c"}
	if m.Enabled() {
		t.Fatal("mailer tanpa SMTP_ADDR harus nonaktif")
	}
	if err := m.Send(context.Background(), "x@y.z", "s", "b"); err != ErrDisabled {
		t.Fatalf("harus ErrDisabled, dapat %v", err)
	}
}

func TestNewMailerSMTPHost(t *testing.T) {
	t.Setenv("SMTP_ADDR", "localhost:1027")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_FROM", `"HR <hr@example.com>"`)
	t.Setenv("SMTP_USER", "hr@example.com")
	m := NewMailer()
	if m.addr != "smtp.example.com:587" || m.user != "hr@example.com" {
		t.Fatalf("addr=%q user=%q", m.addr, m.user)
	}
	if name, addr := m.fromParts(); name != "HR" || addr != "hr@example.com" {
		t.Fatalf("from = %q <%s>", name, addr)
	}
}
