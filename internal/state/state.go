package state

import (
	"jobfinder1000/internal/filter"
	"sync"
)

type WorkerState string

const (
	WorkerIdle       WorkerState = "idle"
	WorkerNavigating WorkerState = "navigating"
	WorkerExtracting WorkerState = "extracting"
	WorkerBlocked    WorkerState = "blocked"
)

type QueueItem struct {
	URL    string `json:"url"`
	Host   string `json:"host"`
	Status string `json:"status"` // "ready" | "host_locked"
}

type QueueSnapshot struct {
	PendingCount int         `json:"pending_count"`
	ActiveHosts  []string    `json:"active_hosts"`
	Items        []QueueItem `json:"items"`
}

type QueueStore struct {
	mu sync.RWMutex
	qs QueueSnapshot
}

func (q *QueueStore) Get() QueueSnapshot {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.qs
}

func (q *QueueStore) Set(qs QueueSnapshot) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.qs = qs
}

type WorkerTelemetry struct {
	WorkerID  int         `json:"workerId"`
	State     WorkerState `json:"state"`
	TargetURL string      `json:"targetUrl,omitempty"`
	Detail    string      `json:"detail,omitempty"`
}

type TelemetryBroker struct {
	mu          sync.RWMutex
	subscribers map[chan WorkerTelemetry]struct{}
	latest      map[int]WorkerTelemetry
}

func NewTelemetryBroker() *TelemetryBroker {
	return &TelemetryBroker{
		subscribers: make(map[chan WorkerTelemetry]struct{}),
		latest:      make(map[int]WorkerTelemetry),
	}
}

func (tb *TelemetryBroker) Broadcast(t WorkerTelemetry) {
	tb.mu.Lock()
	tb.latest[t.WorkerID] = t
	for ch := range tb.subscribers {
		select {
		case ch <- t:
		default:
		}
	}
	tb.mu.Unlock()
}

func (tb *TelemetryBroker) Subscribe() (chan WorkerTelemetry, func()) {
	tb.mu.Lock()
	ch := make(chan WorkerTelemetry, 64)
	for _, t := range tb.latest {
		ch <- t
	}
	tb.subscribers[ch] = struct{}{}
	tb.mu.Unlock()

	unsubscribe := func() {
		tb.mu.Lock()
		delete(tb.subscribers, ch)
		close(ch)
		tb.mu.Unlock()
	}
	return ch, unsubscribe
}

// Data Models
type ScanStatus struct {
	Running             bool     `json:"running"`
	Phase               string   `json:"phase"` // "idle" | "prescan" | "extraction"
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
	Telemetry        *TelemetryBroker
	Queue            *QueueStore
}

func NewAppState() *AppState {
	return &AppState{
		Scans: &StatusStore{},
		SignatureReviews: &SignatureReviewStore{
			Queue:  make([]*ReviewTicket, 0),
			Active: make(map[int]*ReviewTicket),
		},
		Telemetry: NewTelemetryBroker(),
		Queue:     &QueueStore{},
	}
}
