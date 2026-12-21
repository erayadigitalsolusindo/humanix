package main

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/personnel"
)

// sRoutes: modul fitur PRD prioritas S, dipisah dari main.go agar mudah digabung.
func sRoutes(pool *pgxpool.Pool, authSvc *auth.Service, empSvc *employee.Service) []func(chi.Router) {
	return []func(chi.Router){
		personnel.NewHandler(personnel.New(pool), authSvc, empSvc).Routes,
	}
}
