package tracker

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ---- Klien ----

func (s *Service) ListClients(ctx context.Context, companyID uuid.UUID) ([]Client, error) {
	out := []Client{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, COALESCE(contact_name,''), COALESCE(contact_email,''), COALESCE(phone,''), COALESCE(note,''), is_active, created_at
			FROM clients WHERE company_id=$1 ORDER BY is_active DESC, name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Client
			if err := rows.Scan(&c.ID, &c.Name, &c.ContactName, &c.ContactEmail, &c.Phone, &c.Note, &c.IsActive, &c.CreatedAt); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateClient(ctx context.Context, companyID uuid.UUID, in ClientInput) (Client, error) {
	name := strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", name)
	validate.MaxLen(e, "name", name, 160)
	email := strings.TrimSpace(in.ContactEmail)
	if email != "" && !validate.Email(email) {
		e.Add("contact_email", "format email tidak valid")
	}
	if !e.OK() {
		return Client{}, &InputError{Fields: e}
	}
	var c Client
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO clients (company_id, name, contact_name, contact_email, phone, note)
			VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),NULLIF($6,''))
			RETURNING id, name, COALESCE(contact_name,''), COALESCE(contact_email,''), COALESCE(phone,''), COALESCE(note,''), is_active, created_at`,
			companyID, name, strings.TrimSpace(in.ContactName), email, strings.TrimSpace(in.Phone), strings.TrimSpace(in.Note)).
			Scan(&c.ID, &c.Name, &c.ContactName, &c.ContactEmail, &c.Phone, &c.Note, &c.IsActive, &c.CreatedAt)
	})
	if isUnique(err) {
		return Client{}, ErrConflict
	}
	return c, err
}

// ---- Tugas ----

func (s *Service) ListTasks(ctx context.Context, companyID uuid.UUID, status string) ([]Task, error) {
	return s.listTasks(ctx, companyID, status, nil)
}

// ListMyTasks: tugas yang ditugaskan ke karyawan (ESS "Tugas saya").
func (s *Service) ListMyTasks(ctx context.Context, companyID, employeeID uuid.UUID, status string) ([]Task, error) {
	return s.listTasks(ctx, companyID, status, &employeeID)
}

func (s *Service) listTasks(ctx context.Context, companyID uuid.UUID, status string, assignee *uuid.UUID) ([]Task, error) {
	out := []Task{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var st *string
		if strings.TrimSpace(status) != "" {
			v := strings.TrimSpace(status)
			st = &v
		}
		rows, err := tx.Query(ctx, `SELECT t.id, t.client_id, COALESCE(c.name,''), t.title, COALESCE(t.description,''), t.status,
			CASE WHEN t.due_date IS NULL THEN NULL ELSE to_char(t.due_date,'YYYY-MM-DD') END,
			t.assigned_employee_id, COALESCE(e.name,''), t.created_at
			FROM tasks t LEFT JOIN clients c ON c.id=t.client_id LEFT JOIN employees e ON e.id=t.assigned_employee_id
			WHERE t.company_id=$1 AND ($2::text IS NULL OR t.status=$2) AND ($3::uuid IS NULL OR t.assigned_employee_id=$3)
			ORDER BY CASE t.status WHEN 'done' THEN 1 ELSE 0 END, t.due_date NULLS LAST, t.created_at DESC`, companyID, st, assignee)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t Task
			if err := rows.Scan(&t.ID, &t.ClientID, &t.ClientName, &t.Title, &t.Description, &t.Status, &t.DueDate, &t.AssignedEmployee, &t.AssignedName, &t.CreatedAt); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

var taskStatuses = map[string]bool{"todo": true, "in_progress": true, "done": true}

func (s *Service) validateTask(in TaskInput) (validate.Errors, string, *string) {
	e := validate.Errors{}
	title := strings.TrimSpace(in.Title)
	validate.Required(e, "title", title)
	validate.MaxLen(e, "title", title, 200)
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "todo"
	}
	if !taskStatuses[status] {
		e.Add("status", "harus todo, in_progress, atau done")
	}
	var due *string
	if raw := strings.TrimSpace(in.DueDate); raw != "" {
		if _, err := time.Parse("2006-01-02", raw); err != nil {
			e.Add("due_date", "format YYYY-MM-DD")
		} else {
			due = &raw
		}
	}
	return e, status, due
}

func (s *Service) CreateTask(ctx context.Context, companyID, accountID uuid.UUID, in TaskInput) (Task, error) {
	e, status, due := s.validateTask(in)
	if !e.OK() {
		return Task{}, &InputError{Fields: e}
	}
	var id uuid.UUID
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO tasks (company_id, client_id, title, description, status, due_date, assigned_employee_id, created_by)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6::date,$7,$8) RETURNING id`,
			companyID, in.ClientID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), status, due, in.AssignedEmployee, accountID).Scan(&id)
	})
	if err != nil {
		return Task{}, err
	}
	return s.GetTask(ctx, companyID, id)
}

func (s *Service) GetTask(ctx context.Context, companyID, id uuid.UUID) (Task, error) {
	var t Task
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT t.id, t.client_id, COALESCE(c.name,''), t.title, COALESCE(t.description,''), t.status,
			CASE WHEN t.due_date IS NULL THEN NULL ELSE to_char(t.due_date,'YYYY-MM-DD') END,
			t.assigned_employee_id, COALESCE(e.name,''), t.created_at
			FROM tasks t LEFT JOIN clients c ON c.id=t.client_id LEFT JOIN employees e ON e.id=t.assigned_employee_id
			WHERE t.company_id=$1 AND t.id=$2`, companyID, id).
			Scan(&t.ID, &t.ClientID, &t.ClientName, &t.Title, &t.Description, &t.Status, &t.DueDate, &t.AssignedEmployee, &t.AssignedName, &t.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return t, err
}

// UpdateTask mengganti seluruh field tugas (status, tenggat, klien, penanggung jawab).
func (s *Service) UpdateTask(ctx context.Context, companyID, id uuid.UUID, in TaskInput) (Task, error) {
	e, status, due := s.validateTask(in)
	if !e.OK() {
		return Task{}, &InputError{Fields: e}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tasks SET client_id=$3, title=$4, description=NULLIF($5,''), status=$6, due_date=$7::date, assigned_employee_id=$8, updated_at=now()
			WHERE company_id=$1 AND id=$2`,
			companyID, id, in.ClientID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), status, due, in.AssignedEmployee)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.GetTask(ctx, companyID, id)
}

// SetMyTaskStatus: karyawan mengubah status tugas yang ditugaskan kepadanya; tugas orang lain = ErrNotFound.
func (s *Service) SetMyTaskStatus(ctx context.Context, companyID, accountID, employeeID, id uuid.UUID, status string) (Task, error) {
	status = strings.TrimSpace(status)
	if !taskStatuses[status] {
		return Task{}, &InputError{Fields: map[string]string{"status": "harus todo, in_progress, atau done"}}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var old string
		err := tx.QueryRow(ctx, `UPDATE tasks t SET status=$4, updated_at=now()
			FROM (SELECT id, status FROM tasks WHERE company_id=$1 AND id=$2 AND assigned_employee_id=$3 FOR UPDATE) o
			WHERE t.id=o.id RETURNING o.status`, companyID, id, employeeID, status).Scan(&old)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "task.status", "task", id.String(), map[string]any{"from": old, "to": status})
	})
	if err != nil {
		return Task{}, err
	}
	return s.GetTask(ctx, companyID, id)
}
