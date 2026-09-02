package api

import (
	"database/sql"
	"net/http"
	"sync"

	"jobfinder1000/internal/state"
)

// API owns the dependencies shared by the HTTP handlers.
type API struct {
	state *state.AppState
	db    *sql.DB
	sites sync.Mutex
}

// NewRouter constructs the API and exposes its stable HTTP surface.
func NewRouter(appState *state.AppState, db *sql.DB) *http.ServeMux {
	api := &API{state: appState, db: db}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/status", api.handleStatus)
	mux.HandleFunc("/api/scan", api.handleScan)
	mux.HandleFunc("/api/sites", api.handleSites)
	mux.HandleFunc("/api/sites/batch", api.handleSiteBatch)
	mux.HandleFunc("/api/sites/scan", api.handleSiteScan)
	mux.HandleFunc("/api/signature", api.handleSignatureReview)
	mux.HandleFunc("/api/signature/decision", api.handleSignatureDecision)
	mux.HandleFunc("/api/jobs", api.handleJobs)
	mux.HandleFunc("/api/jobs/facets", api.handleJobFacets)
	mux.HandleFunc("/api/dashboard", api.handleDashboard)

	return mux
}
