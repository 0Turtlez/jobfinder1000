package api

import (
	"fmt"
	"net/http"
	"time"

	"jobfinder1000/internal/config"
	"jobfinder1000/internal/scanner"
	"jobfinder1000/internal/state"
)

func (api *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	writeJSON(w, http.StatusOK, api.state.Scans.Get())
}

func (api *API) handleScan(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if api.state.Scans.Get().Running {
		writeAPIError(w, http.StatusConflict, "scan already running")
		return
	}

	targets, err := config.LoadTargetURLs("sites.csv")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}

	api.state.Scans.Update(func(status *state.ScanStatus) {
		*status = state.ScanStatus{
			Running:   true,
			Total:     len(targets),
			StartedAt: time.Now().Format(time.RFC3339),
		}
	})
	go scanner.RunScan(targets, api.state, api.db)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"started": true,
		"sites":   len(targets),
	})
}
