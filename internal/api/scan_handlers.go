package api

import (
	"encoding/json"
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

	api.startScan(w, targets)
}

func (api *API) startScan(w http.ResponseWriter, targets []string) {
	if len(targets) == 0 {
		writeAPIError(w, http.StatusBadRequest, "no active sites selected for scanning")
		return
	}
	api.state.Scans.Update(func(status *state.ScanStatus) {
		*status = state.ScanStatus{
			Running:   true,
			Total:     len(targets),
			StartedAt: time.Now().Format(time.RFC3339),
			Errors:    []string{},
		}
	})
	go scanner.RunScan(targets, api.state, api.db)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"started": true,
		"sites":   len(targets),
	})
}

func (api *API) handleSiteScan(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if api.state.Scans.Get().Running {
		writeAPIError(w, http.StatusConflict, "scan already running")
		return
	}
	var request struct {
		URLs []string `json:"urls"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "provide a JSON body with a urls array")
		return
	}
	api.sites.Lock()
	targets, err := readSiteRegistry(siteRegistryPath)
	api.sites.Unlock()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	allowed := make(map[string]bool, len(targets))
	for _, target := range targets {
		if target.Enabled {
			allowed[target.URL] = true
		}
	}
	selected := make([]string, 0, len(request.URLs))
	for _, raw := range request.URLs {
		url, valid := normalizeSiteURL(raw)
		if !valid || !allowed[url] {
			writeAPIError(w, http.StatusBadRequest, "one or more selected sites are not active registry targets")
			return
		}
		selected = append(selected, url)
	}
	api.startScan(w, uniqueURLs(selected))
}
