package scanner

import (
	"container/heap"
	"context"
	"database/sql"
	"fmt"
	"sync"

	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/logger"
	"jobfinder1000/internal/models"
	"jobfinder1000/internal/state"

	"github.com/mxschmitt/playwright-go"
)

func runExtractionPhase(ctx context.Context, batches []siteBatch, numWorkers int, browserInstance playwright.Browser, db *sql.DB, appState *state.AppState) {
	// 1. Filter discovered links down to direct job postings with absolute URLs
	var newTasks []*models.ExtractTaskData
	seen := make(map[string]bool)

	for _, batch := range batches {
		for _, link := range batch.links {
			absHref := filter.ResolveAbsoluteURL(batch.baseURL, link.Href)
			if seen[absHref] {
				continue
			}
			seen[absHref] = true

			category, priority := categorizeLink(models.Link{Href: absHref, Text: link.Text})
			if category == CategoryJobPosting {
				newTasks = append(newTasks, &models.ExtractTaskData{
					URL:       absHref,
					BaseURL:   batch.baseURL,
					Text:      link.Text,
					Signature: link.Signature,
					Category:  string(category),
					Priority:  priority,
				})
			}
		}
	}

	if len(newTasks) > 0 {
		if err := database.SaveExtractionTaskBatch(db, newTasks); err != nil {
			logger.Log.Error("failed to persist extraction tasks: %v", err)
		}
	}

	// 2. Load pending tasks
	pendingRecords, err := database.LoadPendingExtractionTasks(db)
	if err != nil {
		logger.Log.Error("failed to load pending extraction tasks: %v", err)
		return
	}

	if len(pendingRecords) == 0 {
		logger.Log.Info("Phase 2: No candidate job postings found to extract")
		return
	}

	// 3. Update ScanStatus: Transition to EXTRACTION phase and set Candidate Jobs
	appState.Scans.Update(func(s *state.ScanStatus) {
		s.Phase = "extraction"
		s.PossibleJobs = len(pendingRecords)
		s.Total = len(pendingRecords)
		s.Current = 0
	})

	// 4. Build Priority Queue
	pq := make(PriorityQueue, len(pendingRecords))
	remainingTasks := make([]ExtractTask, len(pendingRecords))

	for i, record := range pendingRecords {
		task := &ExtractTask{
			Link: models.Link{
				Href:      record.URL,
				Text:      record.Text,
				Signature: record.Signature,
			},
			BaseURL:  record.BaseURL,
			Category: LinkCategory(record.Category),
			Priority: record.Priority,
		}
		pq[i] = task
		remainingTasks[i] = *task
	}
	heap.Init(&pq)

	taskQueue := make(chan ExtractTask, len(pq))
	for pq.Len() > 0 {
		task := heap.Pop(&pq).(*ExtractTask)
		taskQueue <- *task
	}
	close(taskQueue)

	// 5. Active Queue State Tracker
	var queueMu sync.Mutex
	activeHosts := make(map[string]int)

	publishExtractionQueue := func() {
		queueMu.Lock()
		defer queueMu.Unlock()

		hosts := make([]string, 0, len(activeHosts))
		for h, c := range activeHosts {
			if c > 1 {
				hosts = append(hosts, fmt.Sprintf("%s (%d)", h, c))
			} else {
				hosts = append(hosts, h)
			}
		}

		limit := 8
		if len(remainingTasks) < limit {
			limit = len(remainingTasks)
		}

		items := make([]state.QueueItem, limit)
		for i := 0; i < limit; i++ {
			t := remainingTasks[i]
			h := cleanHost(t.Link.Href)
			st := "ready"
			if activeHosts[h] >= 3 {
				st = "host_locked"
			} else if activeHosts[h] > 0 {
				st = "shared"
			}
			items[i] = state.QueueItem{
				URL:    t.Link.Href,
				Host:   h,
				Status: st,
			}
		}

		appState.Queue.Set(state.QueueSnapshot{
			PendingCount: len(remainingTasks),
			ActiveHosts:  hosts,
			Items:        items,
		})
	}

	publishExtractionQueue()

	// 6. Launch Extraction Workers
	var extractWg sync.WaitGroup
	strikes := &sync.Map{}

	for w := 1; w <= numWorkers; w++ {
		extractWg.Add(1)
		go func(workerID int) {
			defer extractWg.Done()
			defer appState.Telemetry.Broadcast(state.WorkerTelemetry{
				WorkerID: workerID,
				State:    state.WorkerIdle,
				Detail:   "Thread standby",
			})

			page, pageErr := browserInstance.NewPage()
			if pageErr != nil {
				logger.Log.Error("worker %d failed to create extraction page: %v", workerID, pageErr)
				return
			}
			defer page.Close()

			for {
				select {
				case <-ctx.Done():
					return
				case task, ok := <-taskQueue:
					if !ok {
						return
					}

					host := cleanHost(task.Link.Href)

					// Update active hosts and slice
					queueMu.Lock()
					activeHosts[host]++
					for idx, rem := range remainingTasks {
						if rem.Link.Href == task.Link.Href {
							remainingTasks = append(remainingTasks[:idx], remainingTasks[idx+1:]...)
							break
						}
					}
					queueMu.Unlock()
					publishExtractionQueue()

					appState.Scans.Update(func(s *state.ScanStatus) {
						s.Current++
						s.Site = displaySite(task.BaseURL)
					})

					if val, ok := strikes.Load(host); ok && val.(int) >= 10 {
						_ = database.UpdateExtractionTaskStatus(db, task.Link.Href, "failed")
						appState.Telemetry.Broadcast(state.WorkerTelemetry{
							WorkerID:  workerID,
							State:     state.WorkerBlocked,
							TargetURL: task.Link.Href,
							Detail:    "Domain blocked",
						})
						queueMu.Lock()
						if activeHosts[host] > 1 {
							activeHosts[host]--
						} else {
							delete(activeHosts, host)
						}
						queueMu.Unlock()
						publishExtractionQueue()
						continue
					}

					appState.Telemetry.Broadcast(state.WorkerTelemetry{
						WorkerID:  workerID,
						State:     state.WorkerNavigating,
						TargetURL: task.Link.Href,
						Detail:    "Opening job posting...",
					})

					_ = database.UpdateExtractionTaskStatus(db, task.Link.Href, "in_progress")

					saved := ExtractAndSaveJobs(db, page, []models.Link{task.Link}, task.BaseURL, func(savedCount int) {
						appState.Telemetry.Broadcast(state.WorkerTelemetry{
							WorkerID:  workerID,
							State:     state.WorkerExtracting,
							TargetURL: task.Link.Href,
							Detail:    "Committed schema record",
						})
						appState.Scans.Update(func(s *state.ScanStatus) {
							s.SavedJobs++
						})
					})

					if saved > 0 {
						_ = database.UpdateExtractionTaskStatus(db, task.Link.Href, "completed")
						strikes.Store(host, 0)
					} else {
						_ = database.UpdateExtractionTaskStatus(db, task.Link.Href, "failed")
						val, _ := strikes.LoadOrStore(host, 0)
						count := val.(int) + 1
						strikes.Store(host, count)
						if count >= 10 {
							logger.Log.Warn("10 consecutive extraction failures reached for %s; blocking", host)
							_ = database.RecordBlockedDomain(db, host, "10 consecutive failures during extraction")
						}
					}

					queueMu.Lock()
					if activeHosts[host] > 1 {
						activeHosts[host]--
					} else {
						delete(activeHosts, host)
					}
					queueMu.Unlock()
					publishExtractionQueue()

					appState.Telemetry.Broadcast(state.WorkerTelemetry{
						WorkerID: workerID,
						State:    state.WorkerIdle,
						Detail:   "Thread standby",
					})
				}
			}
		}(w)
	}

	extractWg.Wait()
	appState.Queue.Set(state.QueueSnapshot{})
	logger.Log.Info("Phase 2 complete: All job extraction tasks finished")
}
