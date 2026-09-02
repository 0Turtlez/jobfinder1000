package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"jobfinder1000/internal/config"
	"jobfinder1000/internal/filter"
	"jobfinder1000/internal/scanner"
	"jobfinder1000/internal/state"
)

type API struct {
	state *state.AppState
	db    *sql.DB
}

func NewRouter(appState *state.AppState, db *sql.DB) *http.ServeMux {
	api := &API{state: appState, db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", api.handleStatus)
	mux.HandleFunc("/api/scan", api.handleScan)
	mux.HandleFunc("/api/signature", api.handleSignatureReview)
	mux.HandleFunc("/api/signature/decision", api.handleSignatureDecision)
	mux.HandleFunc("/api/jobs", api.handleJobs)
	mux.HandleFunc("/api/jobs/facets", api.handleJobFacets)
	mux.HandleFunc("/api/dashboard", api.handleDashboard)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (api *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	writeJSON(w, http.StatusOK, api.state.Scans.Get())
}

func (api *API) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	if api.state.Scans.Get().Running {
		writeAPIError(w, http.StatusConflict, "scan already running")
		return
	}
	targets, err := config.LoadTargetURLs("sites.csv")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, fmt.Sprintf("load sites.csv: %v", err))
		return
	}
	api.state.Scans.Update(func(s *state.ScanStatus) {
		*s = state.ScanStatus{Running: true, Total: len(targets), StartedAt: time.Now().Format(time.RFC3339)}
	})
	go scanner.RunScan(targets, api.state, api.db)
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true, "sites": len(targets)})
}

func (api *API) handleSignatureReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	api.state.SignatureReviews.Mu.Lock()
	defer api.state.SignatureReviews.Mu.Unlock()
	if len(api.state.SignatureReviews.Queue) == 0 {
		writeJSON(w, http.StatusOK, state.SignatureReview{Pending: false})
		return
	}
	writeJSON(w, http.StatusOK, api.state.SignatureReviews.Queue[0].Review)
}

type signatureDecisionRequest struct {
	ID       int    `json:"id"`
	Decision string `json:"decision"`
}

func (api *API) handleSignatureDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req signatureDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	api.state.SignatureReviews.Mu.Lock()
	ticket, exists := api.state.SignatureReviews.Active[req.ID]
	if !exists {
		api.state.SignatureReviews.Mu.Unlock()
		writeAPIError(w, http.StatusConflict, "signature review is no longer active or invalid ID")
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
		api.state.SignatureReviews.Mu.Unlock()
		writeAPIError(w, http.StatusBadRequest, "invalid decision")
		return
	}
	delete(api.state.SignatureReviews.Active, req.ID)
	if len(api.state.SignatureReviews.Queue) > 0 {
		api.state.SignatureReviews.Queue = api.state.SignatureReviews.Queue[1:]
	}
	api.state.SignatureReviews.Mu.Unlock()
	ticket.Decision <- decision
	writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
}

type jobDTO struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	Company        string `json:"company"`
	Source         string `json:"source"`
	URL            string `json:"url"`
	Acquired       string `json:"acquired"`
	Location       string `json:"location"`
	Worksite       string `json:"worksite"`
	EmploymentType string `json:"employment_type"`
	FirstPublished string `json:"first_published"`
	UpdatedAt      string `json:"updated_at"`
	Language       string `json:"language"`
	JobField       string `json:"job_field"`
	MinimumSalary  string `json:"minimum_salary"`
	MaximumSalary  string `json:"maximum_salary"`
	DirectApply    bool   `json:"direct_apply"`
	RecordType     string `json:"record_type"`
}

type jobsResponse struct {
	Jobs       []jobDTO `json:"jobs"`
	Page       int      `json:"page"`
	PageSize   int      `json:"page_size"`
	Total      int64    `json:"total"`
	TotalPages int      `json:"total_pages"`
}

// tableColumns keeps the API compatible with databases created by earlier
// scraper versions. Optional fields activate only when their column exists.
func (api *API) tableColumns(table string) (map[string]bool, error) {
	rows, err := api.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func firstColumn(columns map[string]bool, names ...string) string {
	for _, name := range names {
		if columns[name] {
			return name
		}
	}
	return ""
}

func optionalText(columns map[string]bool, name string) string {
	if name != "" && columns[name] {
		return "COALESCE(CAST(n." + name + " AS TEXT), '')"
	}
	return "''"
}

func optionalNumber(columns map[string]bool, name string) string {
	if name != "" && columns[name] {
		return "COALESCE(CAST(n." + name + " AS REAL), 0)"
	}
	return "0"
}

func intQuery(r *http.Request, name string, fallback, minimum, maximum int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return fallback
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// addTextTerms adds a parameterized OR group for terms that occur in scraped
// content. Seniority and experience are not normalized in the current schema,
// so these filters search the title and scraped descriptions.
func addTextTerms(where *[]string, args *[]any, expression string, terms []string) {
	if len(terms) == 0 {
		return
	}
	parts := make([]string, 0, len(terms))
	for _, term := range terms {
		parts = append(parts, "LOWER("+expression+") LIKE ?")
		*args = append(*args, "%"+strings.ToLower(term)+"%")
	}
	*where = append(*where, "("+strings.Join(parts, " OR ")+")")
}

func seniorityTerms(value string) []string {
	terms := map[string][]string{
		"entry":     {"entry level", "junior", "new grad", "new graduate", "graduate program", "intern"},
		"associate": {"associate", "level ii", "level 2"},
		"mid":       {"mid-level", "mid level", "intermediate", "level iii", "level 3"},
		"senior":    {"senior", "sr.", "sr "},
		"lead":      {"lead", "staff", "principal", "architect"},
		"manager":   {"manager", "director", "head of", "vice president", "vp "},
	}

	var result []string
	for _, level := range strings.Split(value, ",") {
		result = append(result, terms[strings.TrimSpace(level)]...)
	}
	return result
}

func experienceTerms(band string) []string {
	switch band {
	case "0-2":
		return []string{"0 years", "1 year", "1+ year", "2 years", "2+ years", "entry level", "new grad", "junior"}
	case "3-5":
		return []string{"3 years", "3+ years", "4 years", "4+ years", "5 years", "5+ years"}
	case "6-8":
		return []string{"6 years", "6+ years", "7 years", "7+ years", "8 years", "8+ years"}
	case "9-plus":
		return []string{"9 years", "9+ years", "10 years", "10+ years", "12 years", "15 years"}
	default:
		return nil
	}
}

func (api *API) handleJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}

	const (
		joins              = " LEFT JOIN next_data n ON j.id = n.job_id LEFT JOIN google_job_data g ON j.id = g.job_id "
		companyExpr        = "COALESCE(NULLIF(n.company_name, ''), NULLIF(n.meta_company, ''), NULLIF(g.hiring_organization, ''), '')"
		locationExpr       = "COALESCE(NULLIF(n.location, ''), NULLIF(g.job_location, ''), NULLIF(g.applicant_location_requirements, ''), '')"
		worksiteExpr       = "COALESCE(NULLIF(n.meta_worksite, ''), NULLIF(g.job_location_type, ''), '')"
		employmentExpr     = "COALESCE(g.employment_type, '')"
		firstPublishedExpr = "COALESCE(NULLIF(n.first_published, ''), NULLIF(g.date_posted, ''), '')"
		updatedExpr        = "COALESCE(n.updated_at, '')"
		languageExpr       = "COALESCE(n.language, '')"
		jobFieldExpr       = "COALESCE(n.meta_job_field, '')"
		minimumSalaryExpr  = "COALESCE(n.min_salary, '')"
		maximumSalaryExpr  = "COALESCE(n.max_salary, '')"
		experienceTextExpr = "COALESCE(j.title, '') || ' ' || COALESCE(n.content, '') || ' ' || COALESCE(g.description, '')"
	)

	where, args := []string{"1=1"}, []any{}
	addLike := func(expression, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		where = append(where, "LOWER(CAST("+expression+" AS TEXT)) LIKE LOWER(?)")
		args = append(args, "%"+value+"%")
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		q = strings.TrimSpace(r.URL.Query().Get("keyword"))
	}
	if q != "" {
		searchable := []string{
			"j.title", "n.title", "n.content", "g.title", "g.description",
			"n.company_name", "n.meta_company", "g.hiring_organization", "n.meta_job_field",
		}
		parts := make([]string, 0, len(searchable))
		for _, expression := range searchable {
			parts = append(parts, "LOWER(CAST("+expression+" AS TEXT)) LIKE LOWER(?)")
			args = append(args, "%"+q+"%")
		}
		where = append(where, "("+strings.Join(parts, " OR ")+")")
	}

	addLike(companyExpr, r.URL.Query().Get("company"))
	addLike("j.site_aquired_from", r.URL.Query().Get("source"))
	addLike(locationExpr, r.URL.Query().Get("location"))
	addLike(worksiteExpr, r.URL.Query().Get("worksite"))
	addLike(employmentExpr, r.URL.Query().Get("employment_type"))
	addLike(languageExpr, r.URL.Query().Get("language"))
	addLike(jobFieldExpr, r.URL.Query().Get("job_field"))
	addTextTerms(&where, &args, experienceTextExpr, seniorityTerms(r.URL.Query().Get("seniority")))
	addTextTerms(&where, &args, experienceTextExpr, experienceTerms(r.URL.Query().Get("experience_band")))

	switch r.URL.Query().Get("record_type") {
	case "next":
		where = append(where, "n.job_id IS NOT NULL")
	case "google":
		where = append(where, "g.job_id IS NOT NULL")
	case "both":
		where = append(where, "n.job_id IS NOT NULL AND g.job_id IS NOT NULL")
	}
	switch r.URL.Query().Get("direct_apply") {
	case "true":
		where = append(where, "COALESCE(g.direct_apply, 0) = 1")
	case "false":
		where = append(where, "COALESCE(g.direct_apply, 0) = 0")
	}
	if r.URL.Query().Get("has_salary") == "true" {
		where = append(where, "(TRIM(COALESCE(n.min_salary, '')) <> '' OR TRIM(COALESCE(n.max_salary, '')) <> '')")
	}
	if r.URL.Query().Get("remote_only") == "true" {
		where = append(where, "LOWER("+worksiteExpr+") LIKE '%remote%'")
	}
	if value := strings.TrimSpace(r.URL.Query().Get("acquired_after")); value != "" {
		where = append(where, "datetime(j.aquired_time) >= datetime(?)")
		args = append(args, value)
	}
	if value := strings.TrimSpace(r.URL.Query().Get("posted_after")); value != "" {
		where = append(where, "datetime("+firstPublishedExpr+") >= datetime(?)")
		args = append(args, value)
	}
	if value := strings.TrimSpace(r.URL.Query().Get("min_salary")); value != "" {
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			where = append(where, "CAST(n.min_salary AS REAL) >= ?")
			args = append(args, number)
		}
	}
	if value := strings.TrimSpace(r.URL.Query().Get("max_salary")); value != "" {
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			where = append(where, "CAST(n.max_salary AS REAL) <= ?")
			args = append(args, number)
		}
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := api.db.QueryRow("SELECT COUNT(*) FROM jobs j"+joins+"WHERE "+whereSQL, args...).Scan(&total); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not count matching jobs")
		return
	}

	sorts := map[string]string{
		"newest":      "datetime(j.aquired_time) DESC",
		"posted":      "datetime(" + firstPublishedExpr + ") DESC",
		"oldest":      "datetime(j.aquired_time) ASC",
		"title":       "LOWER(j.title) ASC",
		"company":     "LOWER(" + companyExpr + ") ASC",
		"salary_high": "CAST(n.max_salary AS REAL) DESC",
	}
	sortExpression, ok := sorts[r.URL.Query().Get("sort")]
	if !ok {
		sortExpression = sorts["newest"]
	}

	page := intQuery(r, "page", 1, 1, 1000000)
	pageSize := intQuery(r, "page_size", 25, 10, 100)
	query := `SELECT
		j.id,
		COALESCE(j.title, ''),
		` + companyExpr + `,
		COALESCE(j.site_aquired_from, ''),
		COALESCE(NULLIF(n.absolute_url, ''), NULLIF(g.url, ''), j.target_url, ''),
		COALESCE(CAST(j.aquired_time AS TEXT), ''),
		` + locationExpr + `,
		` + worksiteExpr + `,
		` + employmentExpr + `,
		` + firstPublishedExpr + `,
		` + updatedExpr + `,
		` + languageExpr + `,
		` + jobFieldExpr + `,
		` + minimumSalaryExpr + `,
		` + maximumSalaryExpr + `,
		COALESCE(g.direct_apply, 0),
		CASE
			WHEN n.job_id IS NOT NULL AND g.job_id IS NOT NULL THEN 'Google + Next'
			WHEN n.job_id IS NOT NULL THEN 'Next'
			WHEN g.job_id IS NOT NULL THEN 'Google'
			ELSE 'Job'
		END
		FROM jobs j` + joins + `
		WHERE ` + whereSQL + `
		ORDER BY ` + sortExpression + `
		LIMIT ? OFFSET ?`

	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := api.db.Query(query, queryArgs...)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not query jobs")
		return
	}
	defer rows.Close()

	jobs := make([]jobDTO, 0, pageSize)
	for rows.Next() {
		var job jobDTO
		if err := rows.Scan(
			&job.ID, &job.Title, &job.Company, &job.Source, &job.URL, &job.Acquired,
			&job.Location, &job.Worksite, &job.EmploymentType, &job.FirstPublished,
			&job.UpdatedAt, &job.Language, &job.JobField, &job.MinimumSalary,
			&job.MaximumSalary, &job.DirectApply, &job.RecordType,
		); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "could not read job result")
			return
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not finish reading results")
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}
	writeJSON(w, http.StatusOK, jobsResponse{
		Jobs: jobs, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages,
	})
}

type facetValue struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

func (api *API) facet(expression, joins string, limit int) ([]facetValue, error) {
	query := "SELECT CAST(" + expression + " AS TEXT), COUNT(*) FROM jobs j " + joins +
		" WHERE " + expression + " IS NOT NULL AND TRIM(CAST(" + expression + " AS TEXT)) <> ''" +
		" GROUP BY CAST(" + expression + " AS TEXT) ORDER BY COUNT(*) DESC, CAST(" + expression + " AS TEXT) ASC LIMIT ?"
	rows, err := api.db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	values := []facetValue{}
	for rows.Next() {
		var value facetValue
		if err := rows.Scan(&value.Value, &value.Count); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (api *API) handleJobFacets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}

	const joins = "LEFT JOIN next_data n ON j.id = n.job_id LEFT JOIN google_job_data g ON j.id = g.job_id"
	facetExpressions := map[string]string{
		"companies":        "COALESCE(NULLIF(n.company_name, ''), NULLIF(n.meta_company, ''), NULLIF(g.hiring_organization, ''), '')",
		"locations":        "COALESCE(NULLIF(n.location, ''), NULLIF(g.job_location, ''), NULLIF(g.applicant_location_requirements, ''), '')",
		"worksites":        "COALESCE(NULLIF(n.meta_worksite, ''), NULLIF(g.job_location_type, ''), '')",
		"employment_types": "COALESCE(g.employment_type, '')",
		"languages":        "COALESCE(n.language, '')",
		"job_fields":       "COALESCE(n.meta_job_field, '')",
	}

	result := map[string][]facetValue{}
	for key, expression := range facetExpressions {
		values, err := api.facet(expression, joins, 100)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "could not load filter options")
			return
		}
		result[key] = values
	}

	sources, err := api.facet("j.site_aquired_from", "", 100)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load sources")
		return
	}
	result["sources"] = sources
	writeJSON(w, http.StatusOK, result)
}

type dashboardResponse struct {
	TotalJobs       int64        `json:"total_jobs"`
	JobsToday       int64        `json:"jobs_today"`
	JobsThisWeek    int64        `json:"jobs_this_week"`
	UniqueSources   int64        `json:"unique_sources"`
	UniqueCompanies int64        `json:"unique_companies"`
	LatestAcquired  string       `json:"latest_acquired"`
	Sources         []facetValue `json:"sources"`
	RecentJobs      []jobDTO     `json:"recent_jobs"`
}

func (api *API) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}

	const (
		joins       = " LEFT JOIN next_data n ON j.id = n.job_id LEFT JOIN google_job_data g ON j.id = g.job_id "
		companyExpr = "COALESCE(NULLIF(n.company_name, ''), NULLIF(n.meta_company, ''), NULLIF(g.hiring_organization, ''), '')"
	)
	statsQuery := `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN datetime(j.aquired_time) >= datetime('now', 'start of day') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN datetime(j.aquired_time) >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
		COUNT(DISTINCT NULLIF(TRIM(j.site_aquired_from), '')),
		COUNT(DISTINCT NULLIF(TRIM(` + companyExpr + `), '')),
		COALESCE(MAX(CAST(j.aquired_time AS TEXT)), '')
		FROM jobs j` + joins

	var dashboard dashboardResponse
	if err := api.db.QueryRow(statsQuery).Scan(
		&dashboard.TotalJobs, &dashboard.JobsToday, &dashboard.JobsThisWeek,
		&dashboard.UniqueSources, &dashboard.UniqueCompanies, &dashboard.LatestAcquired,
	); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load database metrics")
		return
	}

	var err error
	dashboard.Sources, err = api.facet("j.site_aquired_from", "", 12)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load source metrics")
		return
	}

	rows, err := api.db.Query(`SELECT
		j.id,
		COALESCE(j.title, ''),
		` + companyExpr + `,
		COALESCE(j.site_aquired_from, ''),
		COALESCE(NULLIF(n.absolute_url, ''), NULLIF(g.url, ''), j.target_url, ''),
		COALESCE(CAST(j.aquired_time AS TEXT), '')
		FROM jobs j` + joins + `
		ORDER BY datetime(j.aquired_time) DESC
		LIMIT 50`)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load recent records")
		return
	}
	defer rows.Close()

	dashboard.RecentJobs = []jobDTO{}
	for rows.Next() {
		var job jobDTO
		if err := rows.Scan(&job.ID, &job.Title, &job.Company, &job.Source, &job.URL, &job.Acquired); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "could not read recent record")
			return
		}
		dashboard.RecentJobs = append(dashboard.RecentJobs, job)
	}
	if err := rows.Err(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not finish reading recent records")
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}
