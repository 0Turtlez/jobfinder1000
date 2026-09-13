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

func cleanHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

func interleaveByHost(targets []string) []string {
	byHost := make(map[string][]string)
	var hosts []string

	for _, t := range targets {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		h := cleanHost(trimmed)
		if _, exists := byHost[h]; !exists {
			hosts = append(hosts, h)
		}
		byHost[h] = append(byHost[h], trimmed)
	}

	maxLen := 0
	for _, list := range byHost {
		if len(list) > maxLen {
			maxLen = len(list)
		}
	}

	result := make([]string, 0, len(targets))
	for round := 0; round < maxLen; round++ {
		for _, h := range hosts {
			list := byHost[h]
			if round < len(list) {
				result = append(result, list[round])
			}
		}
	}
	return result
}

func runPrescanPhase(targets []string, numWorkers int, browserInstance playwright.Browser, db *sql.DB, appState *state.AppState) []siteBatch {
	logger.Log.Info("Phase 1: Prescanning %d seed targets with %d workers", len(targets), numWorkers)

	_ = database.InitTargetSites(db, targets)

	appState.Scans.Update(func(s *state.ScanStatus) {
		s.Phase = "prescan"
		s.Total = len(targets)
		s.Current = 0
	})

	jobs := make(chan string, numWorkers)
	done := make(chan string, numWorkers)
	strikes := &sync.Map{}

	if blocked, err := database.LoadBlockedDomains(db); err == nil {
		for domain := range blocked {
			strikes.Store(cleanHost(domain), 10)
		}
	}

	var batchMu sync.Mutex
	var prescanBatches []siteBatch

	go dispatchJobs(targets, jobs, done, strikes, db, appState, numWorkers)

	var prescanWg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		prescanWg.Add(1)
		go runPrescanWorker(w+1, &prescanWg, browserInstance, jobs, done, db, appState, strikes, &prescanBatches, &batchMu)
	}

	prescanWg.Wait()
	logger.Log.Info("Phase 1 complete: %d batches collected for extraction", len(prescanBatches))
	return prescanBatches
}

func dispatchJobs(targets []string, jobs chan<- string, done <-chan string, strikes *sync.Map, db *sql.DB, appState *state.AppState, numWorkers int) {
	defer close(jobs)
	defer appState.Queue.Set(state.QueueSnapshot{})

	activeHosts := make(map[string]int)

	totalActive := func() int {
		count := 0
		for _, c := range activeHosts {
			count += c
		}
		return count
	}

	publishQueue := func(pending []string) {
		hosts := make([]string, 0, len(activeHosts))
		for h, count := range activeHosts {
			if count > 1 {
				hosts = append(hosts, fmt.Sprintf("%s (%d)", h, count))
			} else {
				hosts = append(hosts, h)
			}
		}

		limit := 8
		if len(pending) < limit {
			limit = len(pending)
		}

		items := make([]state.QueueItem, limit)
		for i := 0; i < limit; i++ {
			t := pending[i]
			h := cleanHost(t)
			count := activeHosts[h]

			st := "ready"
			if count >= 3 {
				st = "host_locked"
			} else if count > 0 {
				st = "shared"
			}

			items[i] = state.QueueItem{
				URL:    t,
				Host:   h,
				Status: st,
			}
		}

		appState.Queue.Set(state.QueueSnapshot{
			PendingCount: len(pending),
			ActiveHosts:  hosts,
			Items:        items,
		})
	}

	var unblocked []string
	for _, target := range targets {
		trimmed := strings.TrimSpace(target)
		if trimmed == "" {
			continue
		}
		host := cleanHost(trimmed)
		if val, ok := strikes.Load(host); ok && val.(int) >= 10 {
			continue
		}
		unblocked = append(unblocked, trimmed)
	}

	pending := interleaveByHost(unblocked)
	publishQueue(pending)

	for len(pending) > 0 || len(activeHosts) > 0 {
		filtered := pending[:0]
		for _, target := range pending {
			host := cleanHost(target)
			if val, ok := strikes.Load(host); ok && val.(int) >= 10 {
				continue
			}
			filtered = append(filtered, target)
		}
		pending = filtered

		if len(pending) == 0 && len(activeHosts) == 0 {
			break
		}

		jobIndex := -1
		for i, target := range pending {
			host := cleanHost(target)
			if activeHosts[host] < 1 {
				jobIndex = i
				break
			}
		}

		if jobIndex == -1 && totalActive() < numWorkers {
			for i, target := range pending {
				host := cleanHost(target)
				if activeHosts[host] < 3 {
					jobIndex = i
					break
				}
			}
		}

		if jobIndex != -1 {
			jobToRun := pending[jobIndex]
			host := cleanHost(jobToRun)

			select {
			case jobs <- jobToRun:
				activeHosts[host]++
				pending = append(pending[:jobIndex], pending[jobIndex+1:]...)
				publishQueue(pending)
			case finished := <-done:
				finishedHost := cleanHost(finished)
				if activeHosts[finishedHost] > 1 {
					activeHosts[finishedHost]--
				} else {
					delete(activeHosts, finishedHost)
				}
				publishQueue(pending)
			}
		} else {
			if totalActive() == 0 {
				break
			}
			finished := <-done
			finishedHost := cleanHost(finished)
			if activeHosts[finishedHost] > 1 {
				activeHosts[finishedHost]--
			} else {
				delete(activeHosts, finishedHost)
			}
			publishQueue(pending)
		}
	}
}

func runPrescanWorker(workerID int, wg *sync.WaitGroup, browserInstance playwright.Browser, jobs <-chan string, done chan<- string, db *sql.DB, appState *state.AppState, strikes *sync.Map, batches *[]siteBatch, batchMu *sync.Mutex) {
	defer wg.Done()
	defer appState.Telemetry.Broadcast(state.WorkerTelemetry{
		WorkerID: workerID,
		State:    state.WorkerIdle,
		Detail:   "Thread standby",
	})

	page, err := browserInstance.NewPage()
	if err != nil {
		logger.Log.Error("worker %d failed to create page: %v", workerID, err)
		return
	}
	defer page.Close()

	for targetURL := range jobs {
		host := cleanHost(targetURL)

		appState.Scans.Update(func(s *state.ScanStatus) {
			s.Current++
			s.Site = displaySite(targetURL)
		})

		appState.Telemetry.Broadcast(state.WorkerTelemetry{
			WorkerID:  workerID,
			State:     state.WorkerNavigating,
			TargetURL: targetURL,
			Detail:    "Scanning career page for links...",
		})

		links, err := scanSite(db, page, targetURL, func(linkCount int) {
			appState.Scans.Update(func(state *state.ScanStatus) {
				state.LinksChecked += linkCount
			})
			appState.Telemetry.Broadcast(state.WorkerTelemetry{
				WorkerID:  workerID,
				State:     state.WorkerExtracting,
				TargetURL: targetURL,
				Detail:    fmt.Sprintf("Discovered %d links", linkCount),
			})
		})

		appState.Scans.Update(func(state *state.ScanStatus) {
			if err != nil {
				state.FailedSites++
				state.LastError = err.Error()
				errMsg := fmt.Sprintf("[%s]: %v", targetURL, err)
				state.Errors = append(state.Errors, errMsg)
			}
		})

		if err != nil || len(links) == 0 {
			_ = database.UpdateSiteStatus(db, targetURL, "failed")
			val, _ := strikes.LoadOrStore(host, 0)
			count := val.(int) + 1
			strikes.Store(host, count)
			if count >= 10 {
				_ = database.RecordBlockedDomain(db, host, "10 consecutive failures during scan")
				appState.Telemetry.Broadcast(state.WorkerTelemetry{
					WorkerID:  workerID,
					State:     state.WorkerBlocked,
					TargetURL: targetURL,
					Detail:    "Domain blocked (10 strikes)",
				})
			}
		} else {
			_ = database.UpdateSiteStatus(db, targetURL, "completed")
			strikes.Store(host, 0)
			batchMu.Lock()
			*batches = append(*batches, siteBatch{baseURL: targetURL, links: links})
			batchMu.Unlock()
		}

		done <- targetURL

		appState.Telemetry.Broadcast(state.WorkerTelemetry{
			WorkerID: workerID,
			State:    state.WorkerIdle,
			Detail:   "Thread standby",
		})
	}
}

func scanSite(db *sql.DB, page playwright.Page, targetURL string, progress func(int)) ([]models.Link, error) {
	totalScore := 0
	if err := browser.Navigate(page, targetURL); err != nil {
		report := models.SiteAuditReport{
			URL:              targetURL,
			ScannedAt:        time.Now(),
			IsObfuscatedOrJS: true,
			DiagnosticFlags:  []string{fmt.Sprintf("Navigation error: %v", err)},
		}
		_ = analyzer.AppendAuditLog(report)
		return nil, fmt.Errorf("navigation failed: %w", err)
	}

	elements, err := browser.GetElements(page, "a")
	if err != nil {
		return nil, fmt.Errorf("failed to get elements: %w", err)
	}

	links := filter.FilterLinks(elements)
	for i := range links {
		links[i].Href = filter.ResolveAbsoluteURL(targetURL, links[i].Href)
	}

	scoredLinks := filter.ProcessAndTrainLinks(db, links, targetURL, func(models.Link, int) filter.SignatureDecision {
		return filter.SignatureSkip
	})

	for _, link := range links {
		totalScore += scoredLinks[link]
	}

	_ = database.SaveLinkRecordBatch(db, scoredLinks)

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
		URL:                targetURL,
		ScannedAt:          time.Now(),
		TotalLinksFound:    len(links),
		ApprovedJobsCount:  0,
		AvgConfidenceScore: avgScore,
		HasMultiPages:      hasPagination,
		MultiPageNavigated: canNavigate,
		IsObfuscatedOrJS:   isObfuscated,
		DiagnosticFlags:    flags,
	}
	_ = analyzer.AppendAuditLog(report)

	return links, nil
}
