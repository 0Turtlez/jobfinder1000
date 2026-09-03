package state

import (
	"jobfinder1000/internal/filter"
	"sync"
)

// Data Models
type ScanStatus struct {
	Running             bool     `json:"running"`
	Current             int      `json:"current"`
	Total               int      `json:"total"`
	Site                string   `json:"site"`
	LinksChecked        int      `json:"links_checked"`
	PossibleJobs        int      `json:"possible_jobs"`
	SavedJobs           int      `json:"saved_jobs"`
	FailedSites         int      `json:"failed_sites"`
	LastError           string   `json:"last_error"`
	Errors              []string `json:"errors"`
	StartedAt           string   `json:"started_at"`
	FinishedAt          string   `json:"finished_at"`
	WaitingForSignature bool     `json:"waiting_for_signature"`
}

type SignatureReview struct {
	ID        int    `json:"id"`
	Pending   bool   `json:"pending"`
	Text      string `json:"text"`
	URL       string `json:"url"`
	Signature string `json:"signature"`
	BaseScore int    `json:"base_score"`
	Site      string `json:"site"`
}

// Stores
type StatusStore struct {
	mu sync.RWMutex
	s  ScanStatus
}

func (st *StatusStore) Get() ScanStatus {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s
}

func (st *StatusStore) Update(fn func(*ScanStatus)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn(&st.s)
}

type ReviewTicket struct {
	Review   SignatureReview
	Decision chan filter.SignatureDecision
}

type SignatureReviewStore struct {
	Mu     sync.Mutex
	Queue  []*ReviewTicket
	Active map[int]*ReviewTicket
	NextID int
}

// AppState wraps everything together
type AppState struct {
	Scans            *StatusStore
	SignatureReviews *SignatureReviewStore
}

func NewAppState() *AppState {
	return &AppState{
		Scans: &StatusStore{},
		SignatureReviews: &SignatureReviewStore{
			Queue:  make([]*ReviewTicket, 0),
			Active: make(map[int]*ReviewTicket),
		},
	}
}
