package scanner

import (
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"jobfinder1000/internal/analyzer"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/models"
	"jobfinder1000/internal/state"

	"github.com/mxschmitt/playwright-go"
)

// RunScan orchestrates iterating through targets and saving the results.
func RunScan(targets []string, appState *state.AppState, db *sql.DB) {
	defer appState.Scans.Update(func(s *state.ScanStatus) {
		s.Running = false
		s.FinishedAt = time.Now().Format(time.RFC3339)
	})

	pw, browserInstance, page, err := browser.SetUpEngine()
	if err != nil {
		appState.Scans.Update(func(s *state.ScanStatus) { s.LastError = fmt.Sprintf("setup browser: %v", err) })
		return
	}
	defer pw.Stop()
	defer browserInstance.Close()

	for i, targetURL := range targets {
		appState.Scans.Update(func(s *state.ScanStatus) {
			s.Current = i + 1
			s.Site = displaySite(targetURL)
			s.LinksChecked = 0
			s.PossibleJobs = 0
			s.SavedJobs = 0
			s.LastError = ""
		})

		links, possible, saved, err := scanSite(db, page, targetURL, appState, func(links, possible, saved int) {
			appState.Scans.Update(func(s *state.ScanStatus) {
				s.LinksChecked = links
				s.PossibleJobs = possible
				s.SavedJobs = saved
			})
		})

		appState.Scans.Update(func(s *state.ScanStatus) {
			s.LinksChecked = links
			s.PossibleJobs = possible
			s.SavedJobs = saved
			if err != nil {
				s.FailedSites++
				s.LastError = err.Error()
			}
		})
	}
}

// scanSite performs the actual DOM crawling for a single URL.
func scanSite(db *sql.DB, page playwright.Page, targetURL string, appState *state.AppState, progress func(int, int, int)) (int, int, int, error) {
	totalScore := 0
	approvedCount := 0
	var approvedLinks []models.Link

	err := browser.Navigate(page, targetURL)
	if err != nil {
		report := models.SiteAuditReport{
			URL: targetURL, ScannedAt: time.Now(), IsObfuscatedOrJS: true,
			DiagnosticFlags: []string{fmt.Sprintf("Navigation error: %v", err)},
		}
		if auditErr := analyzer.AppendAuditLog(report); auditErr != nil {
			log.Printf("failed to write navigation error to audit log for %s: %v", targetURL, auditErr)
		}
		return 0, 0, 0, fmt.Errorf("navigation failed: %w", err)
	}
	elements, err := browser.GetElements(page, "a")

	links := filter.FilterLinks(elements)
	scoredLinks := filter.ProcessAndTrainLinks(
		links,
		targetURL,
		func(link models.Link, baseScore int) filter.SignatureDecision {
			return requestSignatureReview(link, baseScore, targetURL, appState)
		},
	)

	for link, score := range scoredLinks {
		totalScore += score
		if score >= 20 {
			approvedCount++
			approvedLinks = append(approvedLinks, link)
		}
		if err := database.SaveLinkRecord(db, link, score); err != nil {
			log.Printf("failed to save link %v to DB: %v", link, err)
		}
	}

	avgScore := 0.0
	if len(scoredLinks) > 0 {
		avgScore = float64(totalScore) / float64(len(scoredLinks))
	}

	hasPagination, canNavigate := analyzer.InspectPagination(page)
	isObfuscated, flags := analyzer.DiagnoseSite(page, elements, links, approvedCount)
	report := models.SiteAuditReport{
		URL: targetURL, ScannedAt: time.Now(), TotalLinksFound: len(links), ApprovedJobsCount: approvedCount,
		AvgConfidenceScore: avgScore, HasMultiPages: hasPagination, MultiPageNavigated: canNavigate,
		IsObfuscatedOrJS: isObfuscated, DiagnosticFlags: flags,
	}
	if err := analyzer.AppendAuditLog(report); err != nil {
		log.Printf("failed to write audit log for %s: %v", targetURL, err)
	}

	saved := 0
	if len(approvedLinks) > 0 {
		saved = ExtractAndSaveJobs(db, page, approvedLinks, targetURL, func(savedCount int) {
			if progress != nil {
				progress(len(links), approvedCount, savedCount)
			}
		})
	}
	return len(links), approvedCount, saved, nil
}

func requestSignatureReview(link models.Link, baseScore int, site string, appState *state.AppState) filter.SignatureDecision {
	appState.SignatureReviews.Mu.Lock()
	appState.SignatureReviews.NextID++

	id := appState.SignatureReviews.NextID

	appState.SignatureReviews.Current = state.SignatureReview{
		ID:        id,
		Pending:   true,
		Text:      link.Text,
		URL:       link.Href,
		Signature: link.Signature,
		BaseScore: baseScore,
		Site:      displaySite(site),
	}

	appState.SignatureReviews.Mu.Unlock()

	appState.Scans.Update(func(s *state.ScanStatus) {
		s.WaitingForSignature = true
	})

	decision := <-appState.SignatureReviews.Response

	appState.SignatureReviews.Mu.Lock()
	appState.SignatureReviews.Current.Pending = false
	appState.SignatureReviews.Mu.Unlock()

	appState.Scans.Update(func(s *state.ScanStatus) {
		s.WaitingForSignature = false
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
