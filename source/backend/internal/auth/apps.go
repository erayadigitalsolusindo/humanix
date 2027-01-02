package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/rbac"
)

// Aplikasi yang bisa diberikan per anggota (company_members.apps).
const (
	AppHR  = "hr"
	AppIAS = "ias"
)

var (
	ErrNoApp     = errors.New("akun tidak punya akses ke aplikasi ini")
	ErrAppAccess = errors.New("butuh izin app_access:edit")
	ErrShared    = errors.New("akun juga dipakai di perusahaan lain")
	ErrOutranked = errors.New("peran punya izin yang tidak dimiliki pemberi")
)

// checkEntry: boleh masuk/pindah ke perusahaan lewat kanal ini? Web juga pintu portal, jadi akses IAS cukup
// walau perannya tanpa web:view; API HR tetap ditolak Authenticate. channel "" = hanya cek punya aplikasi.
func checkEntry(role string, perms map[rbac.Perm]bool, apps []string, channel string) error {
	switch {
	case len(apps) == 0, channel == ChannelMobile && !slices.Contains(apps, AppHR):
		return ErrNoApp
	case channel == "", channel == ChannelWeb && slices.Contains(apps, AppIAS), channelAllowed(role, perms, channel):
		return nil
	}
	return ErrChannel
}

// iasChat: akses IAS cukup untuk Chat milik akun itu sendiri, karena panelnya juga tampil di IAS dan portal. Data HR lain tetap ditolak.
func iasChat(r *http.Request, apps []string) bool {
	return slices.Contains(apps, AppIAS) && ChannelOf(r) == ChannelWeb &&
		(r.URL.Path == "/api/v1/me/erachat" || strings.HasPrefix(r.URL.Path, "/api/v1/me/erachat/"))
}

func writeNoApp(w http.ResponseWriter) {
	httpx.Error(w, http.StatusForbidden, "HR-AUTH-021", "Akun Anda tidak punya akses ke aplikasi ini. Hubungi admin HR.", nil)
}

// CanEditApps benar bila akun pemegang app_access:edit (atau owner) di perusahaan. tx harus memakai tenant companyID.
func CanEditApps(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members cm JOIN roles r ON r.id = cm.role_id
		WHERE cm.company_id = $1 AND cm.account_id = $2 AND (r.name = 'owner' OR EXISTS (
			SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.module = 'app_access' AND rp.action = 'edit')))`,
		companyID, accountID).Scan(&ok)
	return ok, err
}

// GuardAccount dipanggil sebelum admin mengganti sandi / memverifikasi email akun lain. Akun berlaku lintas
// perusahaan, jadi di SETIAP perusahaan tempat target punya akses IAS (atau bisa memberikannya), actor wajib
// memegang app_access:edit; kalau tidak ErrAppAccess. tx memakai tenant companyID dan dikembalikan ke situ.
func GuardAccount(ctx context.Context, tx pgx.Tx, companyID, actorID, targetID uuid.UUID) error {
	type membership struct {
		company uuid.UUID
		ias     bool
	}
	// Dikunci agar akses IAS tidak diberikan bersamaan dengan penggantian sandi.
	rows, err := tx.Query(ctx, `SELECT company_id, 'ias' = ANY(apps) FROM company_members WHERE account_id = $1 ORDER BY company_id FOR UPDATE`, targetID)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m membership, err error) {
		err = row.Scan(&m.company, &m.ias)
		return
	})
	if err != nil {
		return err
	}
	setTenant := func(id uuid.UUID) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, id.String())
		return err
	}
	for _, m := range list {
		if err := setTenant(m.company); err != nil {
			return err
		}
		sensitive := m.ias
		if !sensitive {
			if sensitive, err = CanEditApps(ctx, tx, m.company, targetID); err != nil {
				return err
			}
		}
		if !sensitive {
			continue
		}
		ok, err := CanEditApps(ctx, tx, m.company, actorID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrAppAccess
		}
	}
	return setTenant(companyID)
}

// GuardTakeover = GuardShared + GuardAccount, untuk yang bisa membuka akun orang: sandi dan verifikasi email.
func GuardTakeover(ctx context.Context, tx pgx.Tx, companyID, actorID, targetID uuid.UUID) error {
	if err := GuardShared(ctx, tx, companyID, actorID, targetID); err != nil {
		return err
	}
	return GuardAccount(ctx, tx, companyID, actorID, targetID)
}

// GuardShared: akun berlaku lintas perusahaan dan siapa pun bisa dijadikan anggota lewat emailnya. Jadi di perusahaan
// lain yang dimasuki target lebih dulu, atau tempat ia lebih dari karyawan biasa, actor wajib memegang members:edit; kalau tidak ErrShared.
// Perusahaan asal akun tetap bisa mengurusnya walau perusahaan lain menambahkannya belakangan. tx memakai tenant companyID dan dikembalikan ke situ.
func GuardShared(ctx context.Context, tx pgx.Tx, companyID, actorID, targetID uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT o.company_id, o.role_id, o.created_at <= here.created_at FROM company_members o JOIN company_members here ON here.account_id = o.account_id AND here.company_id = $2
		WHERE o.account_id = $1 AND o.company_id <> $2`, targetID, companyID)
	if err != nil {
		return err
	}
	type membership struct {
		Company, Role uuid.UUID
		Earlier       bool
	}
	others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[membership])
	if err != nil {
		return err
	}
	for _, o := range others {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, o.Company.String()); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT NOT $4 AND EXISTS (SELECT 1 FROM roles WHERE id = $3 AND name = 'employee') OR EXISTS (SELECT 1 FROM company_members cm JOIN roles r ON r.id = cm.role_id
			WHERE cm.company_id = $1 AND cm.account_id = $2 AND (r.name = 'owner' OR EXISTS (
				SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.module = 'members' AND rp.action = 'edit')))`, o.Company, actorID, o.Role, o.Earlier).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrShared
		}
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, companyID.String())
	return err
}

// GuardRole menolak peran dengan izin yang tidak dimiliki actor (ErrOutranked): lewat akun berperan itu ia akan mendapatkannya juga.
// Yang tidak dihitung: izin kanal, pengajuan milik sendiri, dan melihat siapa memakai aplikasi apa; admin_hr tidak punya itu, tetapi
// boleh mengangkat karyawan dan auditor. tx memakai tenant companyID.
func GuardRole(ctx context.Context, tx pgx.Tx, companyID, actorID, roleID uuid.UUID) error {
	var over bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM company_members cm JOIN roles r ON r.id = cm.role_id WHERE cm.company_id = $1 AND cm.account_id = $2 AND r.name = 'owner')
		AND EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = $3 AND rp.module NOT IN ('web', 'mobile')
			AND (rp.module, rp.action) NOT IN (('attendance', 'create'), ('leave', 'create'), ('app_access', 'view'))
			AND NOT EXISTS (SELECT 1 FROM company_members cm JOIN role_permissions mine ON mine.role_id = cm.role_id
				WHERE cm.company_id = $1 AND cm.account_id = $2 AND mine.module = rp.module AND mine.action = rp.action))`, companyID, actorID, roleID).Scan(&over)
	if err == nil && over {
		err = ErrOutranked
	}
	return err
}

// ---- batas laju login ----

const (
	loginWindow     = 15 * time.Minute
	loginMaxAccount = 6  // salah ke-1..5 menampilkan sisa 5..1, salah ke-6 mengunci akun
	loginMaxIP      = 50 // satu IP kantor dipakai banyak karyawan
)

// LoginLimitError: terlalu banyak login gagal; coba lagi setelah RetryAfter.
type LoginLimitError struct {
	RetryAfter time.Duration
	IP         bool // yang dibatasi alamat IP, bukan akunnya
}

func (e *LoginLimitError) Error() string { return "terlalu banyak percobaan login gagal" }

// BadLoginError: sandi salah (errors.Is ErrBadCredentials). Left = sisa percobaan sebelum akun dikunci,
// 0 = baru saja dikunci, -1 = tidak diketahui (Redis mati).
type BadLoginError struct{ Left int64 }

func (e *BadLoginError) Error() string { return ErrBadCredentials.Error() }
func (e *BadLoginError) Unwrap() error { return ErrBadCredentials }

// hitLogin menambah hitungan jendela 15 menit dan mengembalikan sisa percobaan.
// Redis gagal/tidak ada = izinkan dengan sisa -1 (sama dengan extapi).
func (s *Service) hitLogin(ctx context.Context, key string, limit int64) (int64, error) {
	if s.rdb == nil {
		return -1, nil
	}
	pipe := s.rdb.TxPipeline()
	pipe.SetNX(ctx, key, 0, loginWindow)
	n := pipe.Incr(ctx, key)
	ttl := pipe.TTL(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Error("login limit", "err", err)
		return -1, nil
	}
	if n.Val() > limit {
		return 0, &LoginLimitError{RetryAfter: ttl.Val()}
	}
	return limit - n.Val(), nil
}

func (s *Service) clearLogin(ctx context.Context, key string) {
	if s.rdb != nil {
		s.rdb.Del(ctx, key)
	}
}

func loginIPKey(ip string) string { return "hr:login-fail:ip:" + ip }

// checkLoginIP menolak IP yang sudah mencapai batas login gagal.
func (s *Service) checkLoginIP(ctx context.Context, ip string) error {
	if s.rdb == nil {
		return nil
	}
	if n, _ := s.rdb.Get(ctx, loginIPKey(ip)).Int(); n < loginMaxIP {
		return nil
	}
	ttl, _ := s.rdb.TTL(ctx, loginIPKey(ip)).Result()
	return &LoginLimitError{RetryAfter: ttl, IP: true}
}

// clientIP: RemoteAddr setelah middleware.RealIP (produksi wajib di belakang proxy yang menimpa X-Forwarded-For).
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func writeLoginLimit(w http.ResponseWriter, e *LoginLimitError) {
	sec := max(1, int(e.RetryAfter.Seconds()))
	msg := "Akun Anda dikunci sementara. Mohon tunggu %d menit."
	if e.IP {
		msg = "Terlalu banyak percobaan masuk yang gagal dari jaringan ini. Mohon tunggu %d menit."
	}
	w.Header().Set("Retry-After", strconv.Itoa(sec))
	// Web dan mobile menghitung mundur dengan mengganti angka "N menit" di pesan ini.
	httpx.Error(w, http.StatusTooManyRequests, "HR-AUTH-022", fmt.Sprintf(msg, (sec+59)/60), map[string]any{"retry_after": sec})
}

// ---- pengiriman perubahan ke IAS ----

// SetIASPush memasang pengirim perubahan akses dan logout ke IAS (ias.Syncer.Run).
func (s *Service) SetIASPush(fn func(ctx context.Context, companyID, accountID uuid.UUID)) {
	s.iasPush = fn
}

// PushIAS mengirim perubahan yang tertunda di latar belakang; dipanggil setelah commit. uuid.Nil = semua perusahaan / semua akun.
func (s *Service) PushIAS(companyID, accountID uuid.UUID) {
	go s.SyncIAS(context.Background(), companyID, accountID)
}

// SyncIAS seperti PushIAS tetapi menunggu selesai. Kegagalan tetap tertunda dan diulang cmd/worker.
func (s *Service) SyncIAS(ctx context.Context, companyID, accountID uuid.UUID) {
	if s.iasPush != nil {
		s.iasPush(ctx, companyID, accountID)
	}
}

// ResendIAS menandai akses IAS akun untuk dikirim ulang karena emailnya berganti.
func ResendIAS(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE company_members SET ias_sync_pending = true WHERE account_id = $1 AND 'ias' = ANY(apps)`, accountID)
	return err
}

// ---- data portal di /auth/me ----

// SetIASOn: environment server memuat alamat IAS.
func (s *Service) SetIASOn(on bool) { s.iasOn = on }

// iasEnabled: false = HR dijual tanpa IAS, jadi web menyembunyikan semua yang menyangkut IAS. Kredensial yang sudah tersimpan
// di perusahaan ini juga berarti IAS dipakai, walau environment-nya kosong.
func (s *Service) iasEnabled(ctx context.Context, companyID uuid.UUID) (on bool, err error) {
	if s.iasOn || companyID == uuid.Nil {
		return s.iasOn, nil
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ias_credentials WHERE company_id = $1)`, companyID).Scan(&on)
	})
	return
}

// SetIASWebURL: alamat web IAS untuk kartu portal; kosong = belum diatur. sso = server OIDC HR aktif, jadi kartu langsung
// memulai login lewat HR; tanpa itu kartu membuka halaman login IAS.
func (s *Service) SetIASWebURL(u string, sso bool) {
	s.iasWebURL, s.iasSSO = strings.TrimRight(u, "/"), sso
}

type companyRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Code string    `json:"code"`
}

// roleLabel: nama tampilan peran pemanggil di perusahaan aktif; kosong bila belum ada perusahaan.
func (s *Service) roleLabel(ctx context.Context, p Principal) (label string, err error) {
	if p.CompanyID == uuid.Nil {
		return "", nil
	}
	err = db.WithCompany(ctx, s.pool, p.CompanyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(r.label, r.name) FROM company_members cm JOIN roles r ON r.id = cm.role_id
			WHERE cm.company_id = $1 AND cm.account_id = $2`, p.CompanyID, p.AccountID).Scan(&label)
	})
	return
}

// myCompanies: perusahaan akun ini, agar portal bisa ganti perusahaan tanpa akses HR.
func (s *Service) myCompanies(ctx context.Context, accountID uuid.UUID) ([]companyRef, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.name, c.code FROM company_members cm JOIN companies c ON c.id = cm.company_id
		WHERE cm.account_id = $1 AND cm.apps <> '{}' ORDER BY c.created_at, c.name`, accountID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[companyRef])
	if out == nil {
		out = []companyRef{}
	}
	return out, err
}
