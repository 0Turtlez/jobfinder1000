package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"jobfinder1000/internal/config"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/scanner"
	"jobfinder1000/internal/state"
)

// API holds our dependencies so handlers don't rely on global variables.
type API struct {
	state *state.AppState
	db    *sql.DB
}

// NewRouter wires up the HTTP routes and injects dependencies.
func NewRouter(appState *state.AppState, db *sql.DB) *http.ServeMux {
	api := &API{
		state: appState,
		db:    db,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", api.handleStatus)
	mux.HandleFunc("/api/scan", api.handleScan)
	mux.HandleFunc("/api/signature", api.handleSignatureReview)
	mux.HandleFunc("/api/signature/decision", api.handleSignatureDecision)

	return mux
}

func (api *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(api.state.Scans.Get())
}

func (api *API) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	current := api.state.Scans.Get()
	if current.Running {
		http.Error(w, "scan already running", http.StatusConflict)
		return
	}

	targets, err := config.LoadTargetURLs("sites.csv")
	if err != nil {
		http.Error(w, fmt.Sprintf("load sites.csv: %v", err), http.StatusInternalServerError)
		return
	}

	api.state.Scans.Update(func(s *state.ScanStatus) {
		*s = state.ScanStatus{Running: true, Total: len(targets), StartedAt: time.Now().Format(time.RFC3339)}
	})

	// Pass dependencies down to the scanner (we will build this package next)
	go scanner.RunScan(targets, api.state, api.db)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"started": true, "sites": len(targets)})
}

func (api *API) handleSignatureReview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	api.state.SignatureReviews.Mu.Lock()
	review := api.state.SignatureReviews.Current
	api.state.SignatureReviews.Mu.Unlock()

	if err := json.NewEncoder(w).Encode(review); err != nil {
		fmt.Printf("encode signature review: %v\n", err)
	}
}

// Request structure required for decoding
type signatureDecisionRequest struct {
	ID       int    `json:"id"`
	Decision string `json:"decision"`
}

func (api *API) handleSignatureDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req signatureDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	api.state.SignatureReviews.Mu.Lock()
	current := api.state.SignatureReviews.Current

	if !current.Pending {
		api.state.SignatureReviews.Mu.Unlock()
		http.Error(w, "no signature waiting for review", http.StatusConflict)
		return
	}

	if req.ID != current.ID {
		api.state.SignatureReviews.Mu.Unlock()
		http.Error(w, "signature review is no longer current", http.StatusConflict)
		return
	}

	var decision filter.SignatureDecision
	switch req.Decision {
	case "job":
		decision = filter.SignatureJob
	case "not_job":
		decision = filter.SignatureNotJob
	case "skip":
		decision = filter.SignatureSkip
	default:
		api.state.SignatureReviews.Mu.Unlock()
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}

	api.state.SignatureReviews.Mu.Unlock()

	select {
	case api.state.SignatureReviews.Response <- decision:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"accepted": true})
	default:
		http.Error(w, "review is no longer waiting", http.StatusConflict)
	}
}
