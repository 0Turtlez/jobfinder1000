package api

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	siteRegistryPath = "sites.csv"
	scanAuditPath    = "site_scans.csv"
)

type siteTarget struct {
	URL                string   `json:"url"`
	Enabled            bool     `json:"enabled"`
	LastScanned        string   `json:"last_scanned"`
	TotalLinks         int      `json:"total_links"`
	ApprovedJobs       int      `json:"approved_jobs"`
	AvgConfidenceScore float64  `json:"avg_confidence_score"`
	Diagnostics        []string `json:"diagnostics"`
}

type siteAudit struct {
	ScannedAt          time.Time
	TotalLinks         int
	ApprovedJobs       int
	AvgConfidenceScore float64
	Diagnostics        []string
}

func (api *API) handleSites(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		api.listSites(w)
	case http.MethodPost:
		api.addSite(w, r)
	case http.MethodPatch:
		api.updateSite(w, r)
	case http.MethodDelete:
		api.deleteSite(w, r)
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (api *API) listSites(w http.ResponseWriter) {
	api.sites.Lock()
	targets, err := readSiteRegistry(siteRegistryPath)
	api.sites.Unlock()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	audits, _ := loadLatestAudits(scanAuditPath)
	for index := range targets {
		if audit, exists := audits[targets[index].URL]; exists {
			targets[index].LastScanned = audit.ScannedAt.Format(time.RFC3339)
			targets[index].TotalLinks = audit.TotalLinks
			targets[index].ApprovedJobs = audit.ApprovedJobs
			targets[index].AvgConfidenceScore = audit.AvgConfidenceScore
			targets[index].Diagnostics = audit.Diagnostics
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Enabled != targets[j].Enabled {
			return targets[i].Enabled
		}
		return targets[i].URL < targets[j].URL
	})
	writeJSON(w, http.StatusOK, map[string]any{"targets": targets, "active_count": countActiveTargets(targets)})
}

func (api *API) addSite(w http.ResponseWriter, r *http.Request) {
	var request struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "provide a JSON body with a site URL")
		return
	}
	targetURL, valid := normalizeSiteURL(request.URL)
	if !valid {
		writeAPIError(w, http.StatusBadRequest, "provide a valid http or https URL")
		return
	}
	api.sites.Lock()
	defer api.sites.Unlock()
	targets, err := readSiteRegistry(siteRegistryPath)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	for _, target := range targets {
		if target.URL == targetURL {
			writeAPIError(w, http.StatusConflict, "this site is already in the registry")
			return
		}
	}
	targets = append(targets, siteTarget{URL: targetURL, Enabled: true})
	if err := writeSiteRegistry(siteRegistryPath, targets); err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("save sites.csv: %v", err))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"target": siteTarget{URL: targetURL, Enabled: true}})
}

// handleSiteBatch expands a paginated URL template into persistent scan
// targets. It supports {%v} (the dashboard's readable form), %v, and {page}.
func (api *API) handleSiteBatch(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var request struct {
		Template string `json:"template"`
		Start    int    `json:"start"`
		End      int    `json:"end"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "provide a template, start page, and end page")
		return
	}
	if request.Start < 0 || request.End < request.Start || request.End-request.Start > 999 {
		writeAPIError(w, http.StatusBadRequest, "choose a page range from 0 to 999 entries")
		return
	}
	if !hasPageToken(request.Template) {
		writeAPIError(w, http.StatusBadRequest, "use one page token: {%v}, %v, or {page}")
		return
	}

	api.sites.Lock()
	defer api.sites.Unlock()
	targets, err := readSiteRegistry(siteRegistryPath)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	existing := make(map[string]bool, len(targets))
	for _, target := range targets {
		existing[target.URL] = true
	}
	added, skipped := 0, 0
	for page := request.Start; page <= request.End; page++ {
		targetURL, valid := normalizeSiteURL(expandPageTemplate(request.Template, page))
		if !valid || existing[targetURL] {
			skipped++
			continue
		}
		targets = append(targets, siteTarget{URL: targetURL, Enabled: true})
		existing[targetURL] = true
		added++
	}
	if added > 0 {
		if err := writeSiteRegistry(siteRegistryPath, targets); err != nil {
			writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("save sites.csv: %v", err))
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"added": added, "skipped": skipped, "total": request.End - request.Start + 1})
}

func (api *API) updateSite(w http.ResponseWriter, r *http.Request) {
	targetURL, valid := normalizeSiteURL(r.URL.Query().Get("url"))
	if !valid {
		writeAPIError(w, http.StatusBadRequest, "provide the target URL in the url query parameter")
		return
	}
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&request); err != nil || request.Enabled == nil {
		writeAPIError(w, http.StatusBadRequest, "provide a JSON enabled boolean")
		return
	}
	api.sites.Lock()
	defer api.sites.Unlock()
	targets, err := readSiteRegistry(siteRegistryPath)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	for index := range targets {
		if targets[index].URL == targetURL {
			targets[index].Enabled = *request.Enabled
			if err := writeSiteRegistry(siteRegistryPath, targets); err != nil {
				writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("save sites.csv: %v", err))
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"target": targets[index]})
			return
		}
	}
	writeAPIError(w, http.StatusNotFound, "site not found")
}

func (api *API) deleteSite(w http.ResponseWriter, r *http.Request) {
	targetURL, valid := normalizeSiteURL(r.URL.Query().Get("url"))
	if !valid {
		writeAPIError(w, http.StatusBadRequest, "provide the target URL in the url query parameter")
		return
	}
	api.sites.Lock()
	defer api.sites.Unlock()
	targets, err := readSiteRegistry(siteRegistryPath)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	kept := make([]siteTarget, 0, len(targets))
	found := false
	for _, target := range targets {
		if target.URL == targetURL {
			found = true
			continue
		}
		kept = append(kept, target)
	}
	if !found {
		writeAPIError(w, http.StatusNotFound, "site not found")
		return
	}
	if err := writeSiteRegistry(siteRegistryPath, kept); err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("save sites.csv: %v", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readSiteRegistry(path string) ([]siteTarget, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	targets := []siteTarget{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		enabled := true
		if strings.HasPrefix(strings.ToLower(line), "# disabled:") {
			enabled = false
			line = strings.TrimSpace(line[len("# disabled:"):])
		} else if strings.HasPrefix(line, "#") || strings.HasPrefix(strings.ToLower(line), "url") {
			continue
		}
		if targetURL, valid := normalizeSiteURL(line); valid {
			targets = append(targets, siteTarget{URL: targetURL, Enabled: enabled})
		}
	}
	return targets, scanner.Err()
}

func writeSiteRegistry(path string, targets []siteTarget) error {
	lines := make([]string, 0, len(targets)+2)
	lines = append(lines, "# JobFinder scan targets")
	for _, target := range targets {
		if target.Enabled {
			lines = append(lines, target.URL)
		} else {
			lines = append(lines, "# disabled: "+target.URL)
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func normalizeSiteURL(raw string) (string, bool) {
	value := strings.Trim(strings.TrimSpace(raw), "'\" ")
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", false
	}
	return parsed.String(), true
}

func hasPageToken(template string) bool {
	return strings.Contains(template, "{%v}") || strings.Contains(template, "%v") || strings.Contains(template, "{page}")
}
func expandPageTemplate(template string, page int) string {
	value := strconv.Itoa(page)
	template = strings.ReplaceAll(template, "{%v}", value)
	template = strings.ReplaceAll(template, "%v", value)
	return strings.ReplaceAll(template, "{page}", value)
}
func uniqueURLs(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}
func countActiveTargets(targets []siteTarget) int {
	total := 0
	for _, target := range targets {
		if target.Enabled {
			total++
		}
	}
	return total
}

func loadLatestAudits(path string) (map[string]siteAudit, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	result := map[string]siteAudit{}
	for index, row := range rows {
		if index == 0 || len(row) < 9 {
			continue
		}
		targetURL, valid := normalizeSiteURL(row[0])
		if !valid {
			continue
		}
		scannedAt, err := time.Parse(time.RFC3339, row[1])
		if err != nil {
			continue
		}
		current, exists := result[targetURL]
		if exists && !scannedAt.After(current.ScannedAt) {
			continue
		}
		links, _ := strconv.Atoi(row[2])
		approved, _ := strconv.Atoi(row[3])
		confidence, _ := strconv.ParseFloat(row[4], 64)
		diagnostics := []string{}
		if flag := strings.TrimSpace(row[8]); flag != "" {
			diagnostics = []string{flag}
		}
		result[targetURL] = siteAudit{ScannedAt: scannedAt, TotalLinks: links, ApprovedJobs: approved, AvgConfidenceScore: confidence, Diagnostics: diagnostics}
	}
	return result, nil
}
