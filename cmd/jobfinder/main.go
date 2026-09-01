package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"jobfinder1000/internal/analyzer"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/models"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"
)

type ScanStatus struct {
	Running      bool   `json:"running"`
	Current      int    `json:"current"`
	Total        int    `json:"total"`
	Site         string `json:"site"`
	LinksChecked int    `json:"links_checked"`
	PossibleJobs int    `json:"possible_jobs"`
	SavedJobs    int    `json:"saved_jobs"`
	FailedSites  int    `json:"failed_sites"`
	LastError    string `json:"last_error"`
	StartedAt    string `json:"started_at"`
	FinishedAt   string `json:"finished_at"`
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
	mux.HandleFunc("/", handleHome)
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/scan", handleScan)

	addr := "127.0.0.1:8787"
	uiURL := "http://" + addr
	fmt.Printf("JobFinder UI: %s\n", uiURL)
	go func() {
		time.Sleep(350 * time.Millisecond)
		if runtime.GOOS == "darwin" {
			_ = exec.Command("open", uiURL).Start()
		}
	}()
	log.Fatal(http.ListenAndServe(addr, mux))
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := template.Must(template.New("home").Parse(homeHTML)).Execute(w, nil); err != nil {
		log.Printf("render UI: %v", err)
	}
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
	scoredLinks := filter.ProcessAndTrainLinks(links, targetURL)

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

const homeHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>JobFinder</title>
<style>
:root{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#151515;background:#f6f6f4}
*{box-sizing:border-box}body{margin:0}.wrap{max-width:760px;margin:56px auto;padding:0 20px}.top{display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:28px}h1{margin:0;font-size:28px}.sub{color:#666;margin-top:5px}.scan{border:0;border-radius:10px;padding:13px 18px;font-size:16px;font-weight:700;background:#171717;color:#fff;cursor:pointer}.scan:disabled{opacity:.45;cursor:not-allowed}.card{background:#fff;border:1px solid #ddd;border-radius:14px;padding:24px}.line{display:flex;justify-content:space-between;gap:18px;align-items:baseline}.label{font-size:14px;color:#727272}.big{font-size:28px;font-weight:750;margin:7px 0 3px}.site{font-size:20px;font-weight:650;word-break:break-word}.bar{height:9px;background:#ececea;border-radius:999px;overflow:hidden;margin:20px 0}.fill{height:100%;width:0;background:#202020;transition:width .25s ease}.stats{display:grid;grid-template-columns:repeat(3,1fr);gap:12px;margin-top:22px}.stat{border-top:1px solid #e7e7e4;padding-top:14px}.num{font-size:24px;font-weight:700}.error{margin-top:18px;padding:12px 14px;border-radius:9px;background:#fff2f0;color:#912018;display:none}.done{color:#27632a;font-weight:650;margin-top:18px;display:none}@media(max-width:540px){.top{align-items:flex-start;flex-direction:column}.scan{width:100%}.stats{grid-template-columns:1fr}.line{align-items:flex-start;flex-direction:column;gap:4px}}
</style>
</head>
<body><main class="wrap">
<div class="top"><div><h1>JobFinder</h1><div class="sub">Scan the sites in sites.csv and save detected jobs.</div></div><button id="scan" class="scan" type="button">Scan All Sites</button></div>
<section class="card" aria-live="polite">
<div class="line"><div><div class="label">Progress</div><div id="progress" class="big">Ready to scan</div></div><div id="count" class="label">0 / 0</div></div>
<div class="bar"><div id="fill" class="fill"></div></div>
<div class="label">Current site</div><div id="site" class="site">—</div>
<div class="stats">
<div class="stat"><div id="links" class="num">0</div><div class="label">links checked</div></div>
<div class="stat"><div id="possible" class="num">0</div><div class="label">possible jobs</div></div>
<div class="stat"><div id="saved" class="num">0</div><div class="label">saved</div></div>
</div>
<div id="error" class="error"></div><div id="done" class="done">Scan complete.</div>
</section>
</main>
<script>
const $=id=>document.getElementById(id); let timer=null;
async function refresh(){
  try{
    const r=await fetch('/api/status',{cache:'no-store'}); const s=await r.json();
    $('scan').disabled=s.running; $('scan').textContent=s.running?'Scanning…':'Scan All Sites';
    $('count').textContent=s.current+' / '+s.total;
    $('site').textContent=s.site||'—'; $('links').textContent=s.links_checked||0; $('possible').textContent=s.possible_jobs||0; $('saved').textContent=s.saved_jobs||0;
    const pct=s.total?Math.round((Math.max(0,s.current-(s.running?1:0))/s.total)*100):0; $('fill').style.width=Math.min(100,pct)+'%';
    $('progress').textContent=s.running?('Scanning '+s.current+' / '+s.total):(s.finished_at?'Finished':'Ready to scan');
    $('error').style.display=s.last_error?'block':'none'; $('error').textContent=s.last_error||'';
    $('done').style.display=(!s.running&&s.finished_at)?'block':'none';
    if(!s.running&&timer){clearInterval(timer);timer=null;}
  }catch(e){$('error').style.display='block';$('error').textContent='Could not read scan status: '+e.message;}
}
$('scan').addEventListener('click',async()=>{
  $('done').style.display='none'; $('error').style.display='none'; $('scan').disabled=true;
  try{const r=await fetch('/api/scan',{method:'POST'});if(!r.ok)throw new Error(await r.text());await refresh();if(!timer)timer=setInterval(refresh,750);}catch(e){$('error').style.display='block';$('error').textContent=e.message;$('scan').disabled=false;}
});
refresh();
</script></body></html>`
