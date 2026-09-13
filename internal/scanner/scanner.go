package scanner

import (
	"context"
	"database/sql"
	"fmt"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/logger"
	"jobfinder1000/internal/models"
	"jobfinder1000/internal/state"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// RunScan orchestrates iterating through targets concurrently and saving the results.
func RunScan(targets []string, appState *state.AppState, db *sql.DB) {
	defer appState.Scans.Update(func(s *state.ScanStatus) {
		s.Running = false
		s.FinishedAt = time.Now().Format(time.RFC3339)
	})

	err := database.ResetActiveExtractionStates(db)
	if err != nil {
		logger.Log.Error("failed to reset stale in-progress extraction tasks: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	pw, browserInstance, _, err := browser.SetUpEngine()
	if err != nil {
		appState.Scans.Update(func(s *state.ScanStatus) {
			errMsg := fmt.Sprintf("setup browser: %v", err)
			s.LastError = fmt.Sprintf("setup browser: %v", err)
			s.Errors = append(s.Errors, errMsg)
		})
		return
	}
	defer pw.Stop()
	defer browserInstance.Close()

	numWorkers := 8

	// Phase 1
	batches := runPrescanPhase(targets, numWorkers, browserInstance, db, appState)

	select {
	case <-ctx.Done():
		logger.Log.Info("Scan interrupted by user")
		return
	default:
	}

	// Phase 2
	runExtractionPhase(ctx, batches, numWorkers, browserInstance, db, appState)
}

// move this to api (this is a frontend decision, not a scanner decision)
func requestSignatureReview(link models.Link, baseScore int, site string, appState *state.AppState) filter.SignatureDecision {
	decisionChan := make(chan filter.SignatureDecision)

	appState.SignatureReviews.Mu.Lock()
	appState.SignatureReviews.NextID++
	id := appState.SignatureReviews.NextID

	review := state.SignatureReview{
		ID:        id,
		Pending:   true,
		Text:      link.Text,
		URL:       link.Href,
		Signature: link.Signature,
		BaseScore: baseScore,
		Site:      displaySite(site),
	}

	ticket := &state.ReviewTicket{
		Review:   review,
		Decision: decisionChan,
	}

	// Push ticket to the queue
	appState.SignatureReviews.Queue = append(appState.SignatureReviews.Queue, ticket)
	appState.SignatureReviews.Active[id] = ticket
	waitingCount := len(appState.SignatureReviews.Queue)
	appState.SignatureReviews.Mu.Unlock()

	appState.Scans.Update(func(s *state.ScanStatus) {
		s.WaitingForSignature = waitingCount > 0
	})

	// Pause ONLY this worker thread until the frontend submits a decision
	decision := <-decisionChan

	appState.SignatureReviews.Mu.Lock()
	waitingCount = len(appState.SignatureReviews.Queue)
	appState.SignatureReviews.Mu.Unlock()

	appState.Scans.Update(func(s *state.ScanStatus) {
		s.WaitingForSignature = waitingCount > 0
	})

	return decision
}
