package attendance

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
)

// ErrDeviceMismatch: karyawan sudah terikat ke perangkat lain (HR-ATT-04).
var ErrDeviceMismatch = errors.New("perangkat tidak terdaftar untuk karyawan ini")

// checkDevice mengikat karyawan ke perangkat dari header X-Device-ID pada pemakaian pertama
// (bind=true), lalu menolak perangkat lain. Tanpa header: hanya boleh selama belum terikat.
func (s *Service) checkDevice(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, actor *uuid.UUID, bind bool) error {
	device := strings.TrimSpace(auth.DeviceIDFrom(ctx))
	var bound *string
	err := tx.QueryRow(ctx, `SELECT device_id FROM employees WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, employeeID).Scan(&bound)
	if err != nil {
		return err
	}
	if bound != nil && strings.TrimSpace(*bound) != "" {
		if device == "" || *bound != device {
			return ErrDeviceMismatch
		}
		return nil
	}
	if device == "" || !bind {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE employees SET device_id=$3, device_bound_at=now(), updated_at=now() WHERE company_id=$1 AND id=$2`,
		companyID, employeeID, device); err != nil {
		return err
	}
	return activity.Log(ctx, tx, companyID, actor, "attendance.device.bind", "employee", employeeID.String(), map[string]any{})
}
