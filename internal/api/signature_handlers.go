package api

import (
	"encoding/json"
	"net/http"

	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/state"
)

type signatureDecisionRequest struct {
	ID       int    `json:"id"`
	Decision string `json:"decision"`
}

func (api *API) handleSignatureReview(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	api.state.SignatureReviews.Mu.Lock()
	defer api.state.SignatureReviews.Mu.Unlock()

	if len(api.state.SignatureReviews.Queue) == 0 {
		writeJSON(w, http.StatusOK, state.SignatureReview{Pending: false})
		return
	}
	writeJSON(w, http.StatusOK, api.state.SignatureReviews.Queue[0].Review)
}

func (api *API) handleSignatureDecision(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	var request signatureDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}

	api.state.SignatureReviews.Mu.Lock()
	ticket, exists := api.state.SignatureReviews.Active[request.ID]
	if !exists {
		api.state.SignatureReviews.Mu.Unlock()
		writeAPIError(w, http.StatusConflict, "signature review is no longer active or invalid ID")
		return
	}
	decision, valid := parseSignatureDecision(request.Decision)
	if !valid {
		api.state.SignatureReviews.Mu.Unlock()
		writeAPIError(w, http.StatusBadRequest, "invalid decision")
		return
	}

	delete(api.state.SignatureReviews.Active, request.ID)
	if len(api.state.SignatureReviews.Queue) > 0 {
		api.state.SignatureReviews.Queue = api.state.SignatureReviews.Queue[1:]
	}
	api.state.SignatureReviews.Mu.Unlock()

	ticket.Decision <- decision
	writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
}

func parseSignatureDecision(value string) (filter.SignatureDecision, bool) {
	switch value {
	case "job":
		return filter.SignatureJob, true
	case "not_job":
		return filter.SignatureNotJob, true
	case "skip":
		return filter.SignatureSkip, true
	default:
		return filter.SignatureSkip, false
	}
}
