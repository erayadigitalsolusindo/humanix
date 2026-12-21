package org

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

// Team: kelompok karyawan (mis. ruangan) dengan satu ketua. Satu karyawan maksimal di satu tim.
type Team struct {
	ID         uuid.UUID    `json:"id"`
	Name       string       `json:"name"`
	Note       string       `json:"note"`
	LeaderID   *uuid.UUID   `json:"leader_id"`
	LeaderName string       `json:"leader_name"`
	Members    []TeamMember `json:"members"`
}

type TeamMember struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	EmployeeNo string    `json:"employee_no"`
	Name       string    `json:"name"`
}

// TeamInput: member_ids menggantikan seluruh anggota; ketua otomatis menjadi anggota.
// Karyawan yang sudah di tim lain dipindah ke tim ini.
type TeamInput struct {
	Name      string      `json:"name"`
	Note      string      `json:"note"`
	LeaderID  *uuid.UUID  `json:"leader_id"`
	MemberIDs []uuid.UUID `json:"member_ids"`
}

func (in *TeamInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Note = strings.TrimSpace(in.Note)
	e := map[string]string{}
	if n := len([]rune(in.Name)); n < 1 || n > 100 {
		e["name"] = "1–100 karakter"
	}
	if len([]rune(in.Note)) > 500 {
		e["note"] = "maksimal 500 karakter"
	}
	if len(e) > 0 {
		return &InputError{Fields: e}
	}
	if in.MemberIDs == nil {
		in.MemberIDs = []uuid.UUID{} // nil = NULL di SQL; ANY(NULL) tidak menghapus anggota lama
	}
	if in.LeaderID != nil && !slices.Contains(in.MemberIDs, *in.LeaderID) {
		in.MemberIDs = append(in.MemberIDs, *in.LeaderID)
	}
	slices.SortFunc(in.MemberIDs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	in.MemberIDs = slices.Compact(in.MemberIDs)
	return nil
}

func (s *Service) ListTeams(ctx context.Context, companyID uuid.UUID) ([]Team, error) {
	out := []Team{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id, t.name, t.note, t.leader_id, COALESCE(e.name,'')
			FROM teams t LEFT JOIN employees e ON e.id = t.leader_id
			WHERE t.company_id=$1 ORDER BY lower(t.name)`, companyID)
		if err != nil {
			return err
		}
		idx := map[uuid.UUID]int{}
		for rows.Next() {
			t := Team{Members: []TeamMember{}}
			if err := rows.Scan(&t.ID, &t.Name, &t.Note, &t.LeaderID, &t.LeaderName); err != nil {
				rows.Close()
				return err
			}
			idx[t.ID] = len(out)
			out = append(out, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		mrows, err := tx.Query(ctx, `SELECT m.team_id, e.id, e.employee_no, e.name
			FROM team_members m JOIN employees e ON e.id = m.employee_id
			WHERE m.company_id=$1 ORDER BY e.name`, companyID)
		if err != nil {
			return err
		}
		defer mrows.Close()
		for mrows.Next() {
			var teamID uuid.UUID
			var m TeamMember
			if err := mrows.Scan(&teamID, &m.EmployeeID, &m.EmployeeNo, &m.Name); err != nil {
				return err
			}
			if i, ok := idx[teamID]; ok {
				out[i].Members = append(out[i].Members, m)
			}
		}
		return mrows.Err()
	})
	return out, err
}

// SaveTeam membuat (id nil) atau mengubah tim beserta anggotanya.
func (s *Service) SaveTeam(ctx context.Context, companyID, actorID uuid.UUID, id *uuid.UUID, in TeamInput) (uuid.UUID, error) {
	if err := in.normalize(); err != nil {
		return uuid.Nil, err
	}
	var teamID uuid.UUID
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Semua anggota harus karyawan aktif perusahaan ini.
		var active int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM employees WHERE company_id=$1 AND id = ANY($2) AND status='active'`,
			companyID, in.MemberIDs).Scan(&active); err != nil {
			return err
		}
		if active != len(in.MemberIDs) {
			return &InputError{Fields: map[string]string{"member_ids": "berisi karyawan yang tidak ada atau nonaktif"}}
		}
		var err error
		if id == nil {
			err = tx.QueryRow(ctx, `INSERT INTO teams (company_id, name, note, leader_id) VALUES ($1,$2,$3,$4) RETURNING id`,
				companyID, in.Name, in.Note, in.LeaderID).Scan(&teamID)
		} else {
			err = tx.QueryRow(ctx, `UPDATE teams SET name=$3, note=$4, leader_id=$5, updated_at=now() WHERE company_id=$1 AND id=$2 RETURNING id`,
				companyID, *id, in.Name, in.Note, in.LeaderID).Scan(&teamID)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM team_members WHERE company_id=$1 AND team_id=$2 AND NOT (employee_id = ANY($3))`,
			companyID, teamID, in.MemberIDs); err != nil {
			return err
		}
		// Karyawan yang dipindah dari tim lain: lepas jabatan ketua di tim lamanya.
		if _, err := tx.Exec(ctx, `UPDATE teams SET leader_id=NULL, updated_at=now() WHERE company_id=$1 AND id<>$2 AND leader_id = ANY($3)`,
			companyID, teamID, in.MemberIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_members (company_id, team_id, employee_id) SELECT $1, $2, unnest($3::uuid[])
			ON CONFLICT (employee_id) DO UPDATE SET team_id = EXCLUDED.team_id, created_at = now()`,
			companyID, teamID, in.MemberIDs); err != nil {
			return err
		}
		action := "team.update"
		if id == nil {
			action = "team.create"
		}
		return activity.Log(ctx, tx, companyID, &actorID, action, "team", teamID.String(),
			map[string]any{"name": in.Name, "leader_id": in.LeaderID, "members": len(in.MemberIDs)})
	})
	return teamID, err
}

func (s *Service) DeleteTeam(ctx context.Context, companyID, actorID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM teams WHERE company_id=$1 AND id=$2 RETURNING name`, companyID, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "team.delete", "team", id.String(), map[string]any{"name": name})
	})
}

func (h *Handler) listTeams(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListTeams(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) saveTeam(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var id *uuid.UUID
	if raw := chi.URLParam(r, "id"); raw != "" {
		v, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
			return
		}
		id = &v
	}
	var in TeamInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	teamID, err := h.svc.SaveTeam(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	status := http.StatusOK
	if id == nil {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, map[string]any{"id": teamID})
}

func (h *Handler) deleteTeam(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteTeam(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
