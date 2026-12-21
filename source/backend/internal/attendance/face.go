package attendance

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

const (
	// FaceDim: panjang embedding SFace (face_recognition_sface_2021dec).
	FaceDim = 128
	// FaceThreshold: ambang cosine bawaan OpenCV FaceRecognizerSF (nilai awal; diatur per perusahaan di attendance_settings).
	FaceThreshold = 0.363
)

var (
	ErrFaceRequired = errors.New("verifikasi wajah wajib")
	ErrFaceMismatch = errors.New("wajah tidak cocok")
	ErrMockLocation = errors.New("lokasi palsu terdeteksi")
	ErrNoConsent    = errors.New("persetujuan data biometrik wajib")
)

type FaceEnrollInput struct {
	Embedding []float32 `json:"embedding"`
	Consent   bool      `json:"consent"`
}

type FaceStatus struct {
	Enrolled  bool       `json:"enrolled"`
	ConsentAt *time.Time `json:"consent_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// SetFaceKey memasang kunci enkripsi templat wajah (SECRET_KEY, 32 byte).
func (s *Service) SetFaceKey(key []byte) { s.faceKey = key }

func validEmbedding(v []float32) bool {
	if len(v) != FaceDim {
		return false
	}
	var n float64
	for _, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
		n += float64(x) * float64(x)
	}
	return n > 0
}

func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decodeVec(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}

func (s *Service) FaceStatus(ctx context.Context, companyID, accountID uuid.UUID) (FaceStatus, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return FaceStatus{}, err
	}
	var st FaceStatus
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT consent_at, updated_at FROM face_templates WHERE company_id=$1 AND employee_id=$2`, companyID, ref.ID).Scan(&st.ConsentAt, &st.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		st.Enrolled = err == nil
		return err
	})
	return st, err
}

// EnrollFace menyimpan (atau mengganti) templat wajah milik sendiri; butuh persetujuan eksplisit.
func (s *Service) EnrollFace(ctx context.Context, companyID, accountID uuid.UUID, in FaceEnrollInput) error {
	if !in.Consent {
		return ErrNoConsent
	}
	if !validEmbedding(in.Embedding) {
		return &InputError{Fields: map[string]string{"embedding": "embedding wajah tidak valid"}}
	}
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	enc, err := crypto.Seal(s.faceKey, encodeVec(in.Embedding))
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := s.checkDevice(ctx, tx, companyID, ref.ID, &accountID, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO face_templates (company_id, employee_id, template, consent_at) VALUES ($1,$2,$3,now())
			ON CONFLICT (company_id, employee_id) DO UPDATE SET template=EXCLUDED.template, consent_at=now(), updated_at=now()`,
			companyID, ref.ID, enc); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.face.enroll", "employee", ref.ID.String(), nil)
	})
}

// DeleteFace menghapus templat wajah karyawan (cabut persetujuan / karyawan keluar).
func (s *Service) DeleteFace(ctx context.Context, companyID, actor, employeeID uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM face_templates WHERE company_id=$1 AND employee_id=$2`, companyID, employeeID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &actor, "attendance.face.delete", "employee", employeeID.String(), nil)
	})
}

// FaceEnrollment: karyawan yang sudah mendaftarkan wajah (untuk layar HR).
type FaceEnrollment struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	ConsentAt  time.Time `json:"consent_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ListFaces mengembalikan daftar karyawan yang punya templat wajah aktif (tanpa data biometrik).
func (s *Service) ListFaces(ctx context.Context, companyID uuid.UUID) ([]FaceEnrollment, error) {
	out := []FaceEnrollment{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT employee_id, consent_at, updated_at FROM face_templates WHERE company_id=$1 ORDER BY updated_at DESC`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var f FaceEnrollment
			if err := rows.Scan(&f.EmployeeID, &f.ConsentAt, &f.UpdatedAt); err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) DeleteMyFace(ctx context.Context, companyID, accountID uuid.UUID) error {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	return s.DeleteFace(ctx, companyID, accountID, ref.ID)
}

// verifyPunch menolak lokasi palsu, lalu mencocokkan wajah bila karyawan sudah mendaftar wajah.
// Skor nil = karyawan belum mendaftar wajah dan perusahaan tidak mewajibkan wajah (presensi selfie biasa).
func (s *Service) verifyPunch(ctx context.Context, companyID, employeeID uuid.UUID, in PunchInput) (*float64, error) {
	if in.IsMocked {
		return nil, ErrMockLocation
	}
	set, err := s.GetSettings(ctx, companyID)
	if err != nil {
		return nil, err
	}
	var enc []byte
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT template FROM face_templates WHERE company_id=$1 AND employee_id=$2`, companyID, employeeID).Scan(&enc)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if set.FaceRequired {
			return nil, ErrFaceNotEnrolled
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(in.FaceEmbedding) == 0 {
		return nil, ErrFaceRequired
	}
	if !validEmbedding(in.FaceEmbedding) {
		return nil, &InputError{Fields: map[string]string{"face_embedding": "embedding wajah tidak valid"}}
	}
	raw, err := crypto.Open(s.faceKey, enc)
	if err != nil {
		return nil, err
	}
	score := cosine(decodeVec(raw), in.FaceEmbedding)
	if score < set.FaceThreshold {
		return nil, ErrFaceMismatch
	}
	return &score, nil
}
