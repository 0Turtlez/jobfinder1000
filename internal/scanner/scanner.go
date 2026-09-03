package scanner

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"jobfinder1000/internal/analyzer"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/logger"
	"jobfinder1000/internal/models"
	"jobfinder1000/internal/state"

	"github.com/mxschmitt/playwright-go"
)

type siteBatch struct {
	baseURL string
	links   []models.Link
}

// RunScan orchestrates iterating through targets concurrently and saving the results.
// Should probabally seperate scanning phases into distinct functions
func RunScan(targets []string, appState *state.AppState, db *sql.DB) {
	defer appState.Scans.Update(func(s *state.ScanStatus) {
		s.Running = false
		s.FinishedAt = time.Now().Format(time.RFC3339)
	})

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

	// Parallelize the scanning of targets using a worker pool pattern
	// Notifies dispatcher when URL finishes
	numWorkers := 5
	batches := runPrescanPhase(targets, numWorkers, browserInstance, db, appState)
	if len(batches) == 0 {
		return
	}

	runExtractionPhase(batches, numWorkers, browserInstance, db, appState)
}
func runExtractionPhase(batches []siteBatch, numWorkers int, browserInstance playwright.Browser, db *sql.DB, appState *state.AppState) {
	// Phase 2: Deep-dive data collection for signature review
	logger.Log.Info("Phase 2: Reviewing %d batches for signature data", len(batches))

	extractQueue := make(chan siteBatch, len(batches))
	for _, b := range batches {
		extractQueue <- b
	}
	close(extractQueue)

	var extractWg sync.WaitGroup
	for w := 1; w <= numWorkers; w++ {
		extractWg.Add(1)

		// seperate into a new function
		go runExtractionWorker(&extractWg, browserInstance, extractQueue, db, appState)
	}

	extractWg.Wait()
	logger.Log.Info("Phase 2 complete: All job extraction task finished")
}

func runExtractionWorker(wg *sync.WaitGroup, browserInstance playwright.Browser, extractQueue chan siteBatch, db *sql.DB, appState *state.AppState) {
	defer wg.Done()
	page, err := browserInstance.NewPage()
	if err != nil {
		logger.Log.Error("worker failed to create page for extraction: %v", err)
		return
	}
	defer page.Close()

	for batch := range extractQueue {
		appState.Scans.Update(func(s *state.ScanStatus) {
			s.Site = displaySite(batch.baseURL)
		})
		ExtractAndSaveJobs(db, page, batch.links, batch.baseURL, func(savedCount int) {
			appState.Scans.Update(func(state *state.ScanStatus) {
				state.PossibleJobs++
				state.SavedJobs++
			})
		})
	}
}

func runPrescanPhase(targets []string, numWorkers int, browserInstance playwright.Browser, db *sql.DB, appState *state.AppState) []siteBatch {

	logger.Log.Info("Phase 1: Scanning %d targets with %d workers", len(targets), numWorkers)

	jobs := make(chan string)
	done := make(chan string)

	strikes := &sync.Map{}

	var batchMu sync.Mutex
	var prescanBatches []siteBatch

	// Start the dispatcher
	go dispatchJobs(targets, jobs, done, strikes)

	var prescanWg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		prescanWg.Add(1)
		go runPrescanWorker(&prescanWg, browserInstance, jobs, done, db, appState, strikes, &prescanBatches, &batchMu)
	}

	// Block until all workers drain the jobs channel and finish
	prescanWg.Wait()
	logger.Log.Info("Phase 1 complete: %d batches collected for signature review", len(prescanBatches))
	return prescanBatches
}

func dispatchJobs(targets []string, jobs chan<- string, done <-chan string, strikes *sync.Map) {
	pending := make([]string, len(targets))
	copy(pending, targets)
	activeHosts := make(map[string]bool)

	for len(pending) > 0 || len(activeHosts) > 0 {
		var jobToRun string
		var jobIndex int = -1

		// Scan for a pending job whose whose host is not currently active
		for i, target := range pending {
			u, err := url.Parse(target)
			host := target
			if err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}

			if val, ok := strikes.Load(host); ok && val.(int) >= 10 {
				logger.Log.Info("10-strike rule reached for %s; dropping queued URL: %s", host, target)

				// Remove the target from pending
				pending = append(pending[:i], pending[i+1:]...)
				i-- // Adjust index since we removed an element
				continue
			}

			// Found a free host and stop looking for a job to dispatch
			if !activeHosts[host] {
				jobToRun = target
				jobIndex = i
				break
			}
		}
		if jobIndex != -1 {
			u, err := url.Parse(jobToRun)
			host := jobToRun
			if err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}

			// Wait to either dispatch the job or receive completion signal
			select {
			case jobs <- jobToRun:
				activeHosts[host] = true
				// Remove the dispatched job from pending
				pending = append(pending[:jobIndex], pending[jobIndex+1:]...)
			case finished := <-done:
				u, _ := url.Parse(finished)
				finishedHost := finished
				if u != nil && u.Hostname() != "" {
					finishedHost = u.Hostname()
				}
				delete(activeHosts, finishedHost)
			}
		} else {
			// All pending jobs are blocked by active hosts, wait for a job to finish
			finished := <-done
			u, _ := url.Parse(finished)
			finishedHost := finished
			if u != nil && u.Hostname() != "" {
				finishedHost = u.Hostname()
			}
			delete(activeHosts, finishedHost)
		}
	}
	close(jobs)
}

func runPrescanWorker(wg *sync.WaitGroup, browserInstance playwright.Browser, jobs <-chan string, done chan<- string, db *sql.DB, appState *state.AppState, strikes *sync.Map, batches *[]siteBatch, batchMu *sync.Mutex) {
	defer wg.Done()

	// Each worker gets its own isolated page tab
	page, err := browserInstance.NewPage()
	if err != nil {
		logger.Log.Error("worker failed to create page: %v", err)
		return
	}
	defer page.Close()

	for targetURL := range jobs {
		appState.Scans.Update(func(s *state.ScanStatus) {
			s.Current++
			s.Site = displaySite(targetURL) // Indicates active working pool
		})

		links, err := scanSite(db, page, targetURL, func(linkCount int) {
			appState.Scans.Update(func(state *state.ScanStatus) {
				state.LinksChecked += linkCount
			})
		})

		appState.Scans.Update(func(state *state.ScanStatus) {
			if err != nil {
				state.FailedSites++
				state.LastError = err.Error()

				// Aggregate errors for reporting
				errMsg := fmt.Sprintf("[%s]: %v", targetURL, err)
				state.Errors = append(state.Errors, errMsg)
			}
		})

		u, _ := url.Parse(targetURL)
		host := targetURL
		if u != nil && u.Hostname() != "" {
			host = u.Hostname()
		}

		if err != nil || len(links) == 0 {
			val, _ := strikes.LoadOrStore(host, 0)
			strikes.Store(host, val.(int)+1)
		} else {
			strikes.Store(host, 0) // Reset strike count on success
			batchMu.Lock()
			*batches = append(*batches, siteBatch{baseURL: targetURL, links: links})
			batchMu.Unlock()
		}

		// Notify dispatcher that this job is done
		done <- targetURL
	}
}

// scanSite performs the actual DOM crawling for a single URL.
func scanSite(db *sql.DB, page playwright.Page, targetURL string, progress func(int)) ([]models.Link, error) {
	totalScore := 0

	// Updated to use the refined Navigate function
	if err := browser.Navigate(page, targetURL); err != nil {
		report := models.SiteAuditReport{
			URL: targetURL, ScannedAt: time.Now(), IsObfuscatedOrJS: true,
			DiagnosticFlags: []string{fmt.Sprintf("Navigation error: %v", err)},
		}
		if auditErr := analyzer.AppendAuditLog(report); auditErr != nil {
			logger.Log.Error("failed to write navigation error to audit log for %s: %v", targetURL, auditErr)
		}
		return nil, fmt.Errorf("navigation failed: %w", err)
	}

	// Updated to use the refactored GetElements function
	elements, err := browser.GetElements(page, "a")
	if err != nil {
		return nil, fmt.Errorf("failed to get elements: %w", err)
	}

	links := filter.FilterLinks(elements)
	scoredLinks := filter.ProcessAndTrainLinks(db,
		links,
		targetURL,
		// Signature scoring is retained for link diagnostics only. Whether the
		// target is a job is now decided by the page's structured job data.
		func(models.Link, int) filter.SignatureDecision { return filter.SignatureSkip },
	)

	for _, link := range links {
		totalScore += scoredLinks[link]
	}

	err = database.SaveLinkRecordBatch(db, scoredLinks)
	if err != nil {
		logger.Log.Error("failed to batch save links for %s: %v", targetURL, err)
	} else {
		logger.Log.Info("batch saved %d links for %s", len(scoredLinks), targetURL)
	}

	avgScore := 0.0
	if len(scoredLinks) > 0 {
		avgScore = float64(totalScore) / float64(len(scoredLinks))
	}

	if progress != nil {
		progress(len(links))
	}

	hasPagination, canNavigate := analyzer.InspectPagination(page)
	isObfuscated, flags := analyzer.DiagnoseSite(page, elements, links, 0)
	report := models.SiteAuditReport{
		URL: targetURL, ScannedAt: time.Now(), TotalLinksFound: len(links), ApprovedJobsCount: 0,
		AvgConfidenceScore: avgScore, HasMultiPages: hasPagination, MultiPageNavigated: canNavigate,
		IsObfuscatedOrJS: isObfuscated, DiagnosticFlags: flags,
	}
	if err := analyzer.AppendAuditLog(report); err != nil {
		logger.Log.Error("failed to write audit log for %s: %v", targetURL, err)
	}

	return links, nil
}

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

func displaySite(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		return strings.Title(parts[len(parts)-2])
	}
	return host
}
