package directory

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
)

type fakeMail struct{ to, body []string }

func (m *fakeMail) Send(_ context.Context, to, _, body string) error {
	m.to, m.body = append(m.to, to), append(m.body, body)
	return nil
}
func (m *fakeMail) Enabled() bool                           { return true }
func (m *fakeMail) SendBestEffort(to, subject, body string) {}

// tokenFrom mengambil token dari tautan "...#token=xxx" di badan email.
func tokenFrom(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "#token=")
	if i < 0 {
		t.Fatalf("tautan token tidak ada: %s", body)
	}
	raw := strings.Fields(body[i+len("#token="):])[0]
	tok, err := url.QueryUnescape(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// HR-ORG-02/05: undangan anggota lewat email (sekali pakai) dan verifikasi email akun lokal.
func TestInvitationAndEmailVerificationDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	svc := New(app)
	ownerEmail := uuid.NewString() + "@undang.test"
	co, err := svc.Bootstrap(ctx, BootstrapInput{Email: ownerEmail, Name: "Pemilik", Password: "Rahasia123!", Organization: "Undang Org", Company: "Undang Co"})
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, co.OrganizationID)
	var ownerID uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email)=$1`, ownerEmail).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, ownerID)

	if _, err := svc.Invite(ctx, co.ID, ownerID, InviteInput{Email: "x@y.test", Role: "employee"}); !errors.Is(err, ErrMailOff) {
		t.Fatalf("tanpa SMTP harus ErrMailOff: %v", err)
	}
	mail := &fakeMail{}
	svc.SetInviteMailer(mail.Send, true, "http://web.test")
	invitee := uuid.NewString() + "@undang.test"
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE lower(email)=$1`, invitee)
	if _, err := svc.Invite(ctx, co.ID, ownerID, InviteInput{Email: invitee, Role: "owner"}); !errors.Is(err, ErrOwnerRole) {
		t.Fatalf("undangan owner harus ditolak: %v", err)
	}
	inv, err := svc.Invite(ctx, co.ID, ownerID, InviteInput{Email: invitee, Role: "manager"})
	if err != nil || inv.Role != "manager" || len(mail.body) != 1 {
		t.Fatalf("undang: %+v %v", inv, err)
	}
	token := tokenFrom(t, mail.body[0])
	info, err := svc.InvitationInfo(ctx, token)
	if err != nil || info.AccountExists || info.Email != invitee || info.CompanyName != "Undang Co" {
		t.Fatalf("info: %+v %v", info, err)
	}
	if list, _ := svc.ListInvitations(ctx, co.ID); len(list) != 1 {
		t.Fatalf("undangan aktif: %+v", list)
	}
	if err := svc.AcceptInvitation(ctx, AcceptInput{Token: token, Name: "Baru", Password: "pendek"}); err == nil {
		t.Fatal("sandi pendek harus ditolak")
	}
	if err := svc.AcceptInvitation(ctx, AcceptInput{Token: token, Name: "Baru", Password: "RahasiaBaru1"}); err != nil {
		t.Fatalf("terima: %v", err)
	}
	if err := svc.AcceptInvitation(ctx, AcceptInput{Token: token, Name: "Baru", Password: "RahasiaBaru1"}); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("undangan sekali pakai: %v", err)
	}
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Minute, time.Hour)
	pair, err := authSvc.Login(ctx, invitee, "RahasiaBaru1")
	if err != nil || pair.CompanyID == nil || *pair.CompanyID != co.ID {
		t.Fatalf("login anggota undangan: %+v %v", pair, err)
	}
	if st, err := authSvc.Security(ctx, pair.Account.ID); err != nil || !st.EmailVerified || st.MFAEnabled {
		t.Fatalf("akun undangan harus terverifikasi: %+v %v", st, err)
	}

	// HR menambah anggota langsung dengan kata sandi, ganti sandi, dan verifikasi email manual.
	manualEmail := uuid.NewString() + "@undang.test"
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE lower(email)=$1`, manualEmail)
	m, err := svc.CreateMember(ctx, co.ID, ownerID, MemberInput{Email: manualEmail, Name: "Manual", Password: "RahasiaAwal1", Role: "employee"})
	if err != nil || m.EmailVerified {
		t.Fatalf("tambah anggota manual: %+v %v", m, err)
	}
	if err := svc.SetMemberPassword(ctx, co.ID, ownerID, m.AccountID, PasswordInput{Password: "pendek"}); err == nil {
		t.Fatal("sandi pendek harus ditolak")
	}
	if err := svc.SetMemberPassword(ctx, co.ID, ownerID, m.AccountID, PasswordInput{Password: "RahasiaBaru2"}); err != nil {
		t.Fatalf("ganti sandi anggota: %v", err)
	}
	if _, err := authSvc.Login(ctx, manualEmail, "RahasiaBaru2"); err != nil {
		t.Fatalf("login sandi baru: %v", err)
	}
	if _, err := svc.VerifyMemberEmail(ctx, co.ID, ownerID, m.AccountID); err != nil {
		t.Fatalf("verifikasi email manual: %v", err)
	}
	list, err := svc.ListMembers(ctx, co.ID)
	if err != nil {
		t.Fatalf("daftar anggota: %v", err)
	}
	found := false
	for _, it := range list {
		if it.AccountID == m.AccountID {
			found = it.EmailVerified
		}
	}
	if !found {
		t.Fatalf("email manual harus terverifikasi: %+v", list)
	}

	// Verifikasi email akun lokal (butuh Redis).
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL kosong: bagian verifikasi email dilewati")
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	if _, err := owner.Exec(ctx, `UPDATE accounts SET email_verified_at=NULL WHERE id=$1`, ownerID); err != nil {
		t.Fatal(err)
	}
	am := &fakeMail{}
	authSvc.SetEmailVerifier(rdb, am)
	authSvc.SetWebBaseURL("http://web.test")
	if err := authSvc.SendEmailVerification(ctx, ownerID); err != nil || len(am.body) != 1 {
		t.Fatalf("kirim verifikasi: %v", err)
	}
	vt := tokenFrom(t, am.body[0])
	if err := authSvc.VerifyEmail(ctx, vt); err != nil {
		t.Fatalf("verifikasi: %v", err)
	}
	if err := authSvc.VerifyEmail(ctx, vt); !errors.Is(err, auth.ErrVerifyInvalid) {
		t.Fatalf("tautan verifikasi sekali pakai: %v", err)
	}
	if st, _ := authSvc.Security(ctx, ownerID); !st.EmailVerified {
		t.Fatal("email pemilik harus terverifikasi")
	}
}
