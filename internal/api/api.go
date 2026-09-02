package api

import (
	"database/sql"
	"net/http"

	"jobfinder1000/internal/state"
)

// API owns the dependencies shared by the HTTP handlers.
type API struct {
	state *state.AppState
	db    *sql.DB
}

// NewRouter constructs the API and exposes its stable HTTP surface.
func NewRouter(appState *state.AppState, db *sql.DB) *http.ServeMux {
	api := &API{state: appState, db: db}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/status", api.handleStatus)
	mux.HandleFunc("/api/scan", api.handleScan)
	mux.HandleFunc("/api/signature", api.handleSignatureReview)
	mux.HandleFunc("/api/signature/decision", api.handleSignatureDecision)
	mux.HandleFunc("/api/jobs", api.handleJobs)
	mux.HandleFunc("/api/jobs/facets", api.handleJobFacets)
	mux.HandleFunc("/api/dashboard", api.handleDashboard)

	return mux
}
