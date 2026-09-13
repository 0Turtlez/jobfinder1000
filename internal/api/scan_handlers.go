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

type capacityRequest struct {
	Capacity int `json:"capacity"`
}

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
		writeAPIError(w, http.StatusConflict, "scan is already running")
		return
	}

	targets, err := config.LoadTargetURLs("sites.csv")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("failed to load target URLs: %v", err))
		return
	}

	api.startScan(w, targets)
}

func (api *API) handleScanPause(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	api.state.Scans.Update(func(status *state.ScanStatus) {
		status.Running = false
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"paused":  true,
		"message": "scan paused successfully",
	})
}

func (api *API) handleScanReset(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	api.state.Scans.Update(func(status *state.ScanStatus) {
		*status = state.ScanStatus{
			Running: false,
			Total:   0,
			Errors:  []string{},
		}
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"reset":   true,
		"message": "scan queue reset",
	})
}

func (api *API) handleScanCapacity(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	var req capacityRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, fmt.Sprintf("invalid request payload: %v", err))
		return
	}

	if req.Capacity < 1 {
		writeAPIError(w, http.StatusBadRequest, "capacity must be a positive integer")
		return
	}

	api.state.Scans.Update(func(status *state.ScanStatus) {
		// Implement for worker concurrency
		// status.Capacity = req.Capacity
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"capacity": req.Capacity,
		"updated":  true,
	})
}

func (api *API) startScan(w http.ResponseWriter, targets []string) {
	if len(targets) == 0 {
		writeAPIError(w, http.StatusBadRequest, "no target URLs found to scan")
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

	api.state.Scans.Update(func(status *state.ScanStatus) {
		*status = state.ScanStatus{
			Running:   true,
			Phase:     "prescan",
			Total:     len(targets),
			StartedAt: time.Now().Format(time.RFC3339),
			Errors:    []string{},
		}
	})

	// In handleScanReset
	api.state.Scans.Update(func(status *state.ScanStatus) {
		*status = state.ScanStatus{
			Running: false,
			Phase:   "idle",
			Total:   0,
			Errors:  []string{},
		}
	})
	go scanner.RunScan(targets, api.state, api.db)

	writeJSON(w, http.StatusOK, map[string]any{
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

func (api *API) handleScannerTelemetry(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAPIError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsubscribe := api.state.Telemetry.Subscribe()
	defer unsubscribe()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case item, ok := <-ch:
			if !ok {
				return
			}
			data, err := json.Marshal(item)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

func (api *API) handleEvents(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAPIError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	// SSE and CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsubscribe := api.state.Telemetry.Subscribe()
	defer unsubscribe()

	// Send initial status on connect
	if initialStatus, err := json.Marshal(api.state.Scans.Get()); err == nil {
		fmt.Fprintf(w, "event: status\ndata: %s\n\n", initialStatus)
		flusher.Flush()
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return

		// Stream worker telemetry to addEventListener('worker')
		case item, ok := <-ch:
			if !ok {
				return
			}
			if data, err := json.Marshal(item); err == nil {
				fmt.Fprintf(w, "event: worker\ndata: %s\n\n", data)
				flusher.Flush()
			}

			// Periodic status pulse to addEventListener('status')
		case <-ticker.C:
			currentStatus := api.state.Scans.Get()
			if data, err := json.Marshal(currentStatus); err == nil {
				fmt.Fprintf(w, "event: status\ndata: %s\n\n", data)
				flusher.Flush()
			}

			// Broadcast queue inspection
			qSnap := api.state.Queue.Get()
			if qData, err := json.Marshal(qSnap); err == nil {
				fmt.Fprintf(w, "event: queue\ndata: %s\n\n", qData)
				flusher.Flush()
			}
		}
	}
}
