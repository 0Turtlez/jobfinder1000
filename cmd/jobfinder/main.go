package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"jobfinder1000/internal/analyzer"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/models"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"
)

type ScanStatus struct {
	Running             bool   `json:"running"`
	Current             int    `json:"current"`
	Total               int    `json:"total"`
	Site                string `json:"site"`
	LinksChecked        int    `json:"links_checked"`
	PossibleJobs        int    `json:"possible_jobs"`
	SavedJobs           int    `json:"saved_jobs"`
	FailedSites         int    `json:"failed_sites"`
	LastError           string `json:"last_error"`
	StartedAt           string `json:"started_at"`
	FinishedAt          string `json:"finished_at"`
	WaitingForSignature bool   `json:"waiting_for_signature"`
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

type SignatureDecisionRequest struct {
	ID       int    `json:"id"`
	Decision string `json:"decision"`
}

type signatureReviewStore struct {
	mu       sync.Mutex
	nextID   int
	current  SignatureReview
	response chan filter.SignatureDecision
}

var signatureReviews = signatureReviewStore{
	response: make(chan filter.SignatureDecision),
}

type statusStore struct {
	mu sync.RWMutex
	s  ScanStatus
}

func (st *statusStore) get() ScanStatus {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s
}

func (st *statusStore) update(fn func(*ScanStatus)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn(&st.s)
}

var scans statusStore

func main() {
	mux := http.NewServeMux()

	// Only API routes remain
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/scan", handleScan)
	mux.HandleFunc("/api/signature", handleSignatureReview)
	mux.HandleFunc("/api/signature/decision", handleSignatureDecision)

	addr := "127.0.0.1:8787"
	fmt.Printf("JobFinder API running on: http://%s\n", addr)

	log.Fatal(http.ListenAndServe(addr, mux))
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(scans.get())
}

func handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	current := scans.get()
	if current.Running {
		http.Error(w, "scan already running", http.StatusConflict)
		return
	}

	targets, err := analyzer.LoadTargetURLs("sites.csv")
	if err != nil {
		http.Error(w, fmt.Sprintf("load sites.csv: %v", err), http.StatusInternalServerError)
		return
	}

	scans.update(func(s *ScanStatus) {
		*s = ScanStatus{Running: true, Total: len(targets), StartedAt: time.Now().Format(time.RFC3339)}
	})

	go runScan(targets)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"started": true, "sites": len(targets)})
}

func runScan(targets []string) {
	defer scans.update(func(s *ScanStatus) {
		s.Running = false
		s.FinishedAt = time.Now().Format(time.RFC3339)
	})

	pw, browserInstance, page, err := browser.SetUpEngine()
	if err != nil {
		scans.update(func(s *ScanStatus) { s.LastError = fmt.Sprintf("setup browser: %v", err) })
		return
	}
	defer pw.Stop()
	defer browserInstance.Close()

	db, err := database.InitDB("jobs.db")
	if err != nil {
		scans.update(func(s *ScanStatus) { s.LastError = fmt.Sprintf("open database: %v", err) })
		return
	}
	defer db.Close()

	for i, targetURL := range targets {
		scans.update(func(s *ScanStatus) {
			s.Current = i + 1
			s.Site = displaySite(targetURL)
			s.LinksChecked = 0
			s.PossibleJobs = 0
			s.SavedJobs = 0
			s.LastError = ""
		})

		links, possible, saved, err := scanSite(db, page, targetURL, func(links, possible, saved int) {
			scans.update(func(s *ScanStatus) {
				s.LinksChecked = links
				s.PossibleJobs = possible
				s.SavedJobs = saved
			})
		})
		scans.update(func(s *ScanStatus) {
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

func requestSignatureReview(
	link models.Link,
	baseScore int,
	site string,
) filter.SignatureDecision {
	signatureReviews.mu.Lock()
	signatureReviews.nextID++

	id := signatureReviews.nextID

	signatureReviews.current = SignatureReview{
		ID:        id,
		Pending:   true,
		Text:      link.Text,
		URL:       link.Href,
		Signature: link.Signature,
		BaseScore: baseScore,
		Site:      displaySite(site),
	}

	signatureReviews.mu.Unlock()

	scans.update(func(s *ScanStatus) {
		s.WaitingForSignature = true
	})

	decision := <-signatureReviews.response

	signatureReviews.mu.Lock()
	signatureReviews.current.Pending = false
	signatureReviews.mu.Unlock()

	scans.update(func(s *ScanStatus) {
		s.WaitingForSignature = false
	})

	return decision
}

func handleSignatureReview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	review := getSignatureReview()

	if err := json.NewEncoder(w).Encode(review); err != nil {
		log.Printf("encode signature review: %v", err)
	}
}

func handleSignatureDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req SignatureDecisionRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	signatureReviews.mu.Lock()

	current := signatureReviews.current

	if !current.Pending {
		signatureReviews.mu.Unlock()
		http.Error(w, "no signature waiting for review", http.StatusConflict)
		return
	}

	if req.ID != current.ID {
		signatureReviews.mu.Unlock()
		http.Error(w, "signature review is no longer current", http.StatusConflict)
		return
	}

	var decision filter.SignatureDecision

	switch req.Decision {
	case "job":
		decision = filter.SignatureJob

	case "not_job":
		decision = filter.SignatureNotJob

	case "skip":
		decision = filter.SignatureSkip

	default:
		signatureReviews.mu.Unlock()
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}

	signatureReviews.mu.Unlock()

	select {
	case signatureReviews.response <- decision:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{
			"accepted": true,
		})

	default:
		http.Error(w, "review is no longer waiting", http.StatusConflict)
	}
}

func getSignatureReview() SignatureReview {
	signatureReviews.mu.Lock()
	defer signatureReviews.mu.Unlock()

	return signatureReviews.current
}

func scanSite(db *sql.DB, page playwright.Page, targetURL string, progress func(int, int, int)) (int, int, int, error) {
	totalScore := 0
	approvedCount := 0
	var approvedLinks []models.Link

	elements, err := browser.GotoURLNetIdle(page, targetURL, "a")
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

	links := filter.FilterLinks(elements)
	scoredLinks := filter.ProcessAndTrainLinks(
		links,
		targetURL,
		func(link models.Link, baseScore int) filter.SignatureDecision {
			return requestSignatureReview(link, baseScore, targetURL)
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
		saved = filter.SearchFilteredElements(db, page, approvedLinks, targetURL, func(savedCount int) {
			if progress != nil {
				progress(len(links), approvedCount, savedCount)
			}
		})
	}
	return len(links), approvedCount, saved, nil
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
