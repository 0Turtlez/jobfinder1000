package scanner

import (
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"jobfinder1000/internal/analyzer"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/models"
	"jobfinder1000/internal/state"

	"github.com/mxschmitt/playwright-go"
)

// RunScan orchestrates iterating through targets concurrently and saving the results.
func RunScan(targets []string, appState *state.AppState, db *sql.DB) {
	defer appState.Scans.Update(func(s *state.ScanStatus) {
		s.Running = false
		s.FinishedAt = time.Now().Format(time.RFC3339)
	})

	pw, browserInstance, _, err := browser.SetUpEngine()
	if err != nil {
		appState.Scans.Update(func(s *state.ScanStatus) { s.LastError = fmt.Sprintf("setup browser: %v", err) })
		return
	}
	defer pw.Stop()
	defer browserInstance.Close()

	// Parallelize the scanning of targets using a worker pool pattern
	numWorkers := 5
	jobs := make(chan string, len(targets))

	// Load all targets into the jobs channel queue
	for _, target := range targets {
		jobs <- target
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 1; w <= numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			// Each worker gets its own isolated page tab
			page, err := browserInstance.NewPage()
			if err != nil {
				log.Printf("worker failed to create page: %v", err)
				return
			}
			defer page.Close()

			for targetURL := range jobs {
				appState.Scans.Update(func(s *state.ScanStatus) {
					s.Current++
					s.Site = displaySite(targetURL) // Indicates active working pool
				})

				_, _, _, err := scanSite(db, page, targetURL, func(l, p, s int) {
					appState.Scans.Update(func(state *state.ScanStatus) {
						state.LinksChecked += l
						state.PossibleJobs += p
						state.SavedJobs += s
					})
				})

				appState.Scans.Update(func(state *state.ScanStatus) {
					// We removed the double-counting here.
					// Now we only check for errors from the scan.
					if err != nil {
						state.FailedSites++
						state.LastError = err.Error()
					}
				})
			}
		}()
	}

	// Block until all workers drain the jobs channel and finish
	wg.Wait()
}

// scanSite performs the actual DOM crawling for a single URL.
func scanSite(db *sql.DB, page playwright.Page, targetURL string, progress func(int, int, int)) (int, int, int, error) {
	totalScore := 0

	// Updated to use the refined Navigate function
	if err := browser.Navigate(page, targetURL); err != nil {
		report := models.SiteAuditReport{
			URL: targetURL, ScannedAt: time.Now(), IsObfuscatedOrJS: true,
			DiagnosticFlags: []string{fmt.Sprintf("Navigation error: %v", err)},
		}
		if auditErr := analyzer.AppendAuditLog(report); auditErr != nil {
			log.Printf("failed to write navigation error to audit log for %s: %v", targetURL, auditErr)
		}
		return 0, 0, 0, fmt.Errorf("navigation failed: %w", err)
	}

	// Updated to use the refactored GetElements function
	elements, err := browser.GetElements(page, "a")
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to get elements: %w", err)
	}

	links := filter.FilterLinks(elements)
	scoredLinks := filter.ProcessAndTrainLinks(
		links,
		targetURL,
		// Signature scoring is retained for link diagnostics only. Whether the
		// target is a job is now decided by the page's structured job data.
		func(models.Link, int) filter.SignatureDecision { return filter.SignatureSkip },
	)

	for _, link := range links {
		score := scoredLinks[link]
		totalScore += score
		if err := database.SaveLinkRecord(db, link, score); err != nil {
			log.Printf("failed to save link %v to DB: %v", link, err)
		}
	}

	avgScore := 0.0
	if len(scoredLinks) > 0 {
		avgScore = float64(totalScore) / float64(len(scoredLinks))
	}

	// The candidate count is deliberately not treated as a possible-job count.
	// A record becomes a possible job only after structured data validates it.
	if progress != nil {
		progress(len(links), 0, 0)
	}

	saved := 0
	if len(links) > 0 {
		saved = ExtractAndSaveJobs(db, page, links, targetURL, func(savedCount int) {
			if progress != nil {
				progress(0, 1, 1)
			}
		})
	}

	hasPagination, canNavigate := analyzer.InspectPagination(page)
	isObfuscated, flags := analyzer.DiagnoseSite(page, elements, links, saved)
	report := models.SiteAuditReport{
		URL: targetURL, ScannedAt: time.Now(), TotalLinksFound: len(links), ApprovedJobsCount: saved,
		AvgConfidenceScore: avgScore, HasMultiPages: hasPagination, MultiPageNavigated: canNavigate,
		IsObfuscatedOrJS: isObfuscated, DiagnosticFlags: flags,
	}
	if err := analyzer.AppendAuditLog(report); err != nil {
		log.Printf("failed to write audit log for %s: %v", targetURL, err)
	}

	return len(links), saved, saved, nil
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
