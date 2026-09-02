package api

import (
	"net/http"
	"strconv"
	"strings"
)

var (
	jobJoins = " LEFT JOIN next_data n ON j.id = n.job_id" +
		" LEFT JOIN google_job_data g ON j.id = g.job_id "

	// Scrapers can serialize absent nested JSON values as the literal text "null".
	// Every expression below normalizes those sentinels before they reach facets,
	// filters, or the browser. Existing data is therefore repaired on read.
	jobCompanyExpr = "COALESCE(NULLIF(" + cleanTextExpr("n.company_name") + ", '')," +
		" NULLIF(" + cleanTextExpr("n.meta_company") + ", ''), NULLIF(" + cleanTextExpr("g.hiring_organization") + ", ''), '')"
	jobLocationExpr = "COALESCE(NULLIF(" + cleanTextExpr("n.location") + ", ''), NULLIF(" + cleanTextExpr("g.job_location") + ", '')," +
		" NULLIF(" + cleanTextExpr("g.applicant_location_requirements") + ", ''), '')"
	jobWorksiteExpr       = "COALESCE(NULLIF(" + cleanTextExpr("n.meta_worksite") + ", ''), NULLIF(" + cleanTextExpr("g.job_location_type") + ", ''), '')"
	jobEmploymentExpr     = cleanTextExpr("g.employment_type")
	jobFirstPublishedExpr = "COALESCE(NULLIF(" + cleanTextExpr("n.first_published") + ", ''), NULLIF(" + cleanTextExpr("g.date_posted") + ", ''), '')"
	jobUpdatedExpr        = cleanTextExpr("n.updated_at")
	jobLanguageExpr       = cleanTextExpr("n.language")
	jobFieldExpr          = cleanTextExpr("n.meta_job_field")
	jobMinimumSalaryExpr  = cleanTextExpr("n.min_salary")
	jobMaximumSalaryExpr  = cleanTextExpr("n.max_salary")
	jobDescriptionExpr    = "COALESCE(NULLIF(" + cleanTextExpr("n.content") + ", ''), NULLIF(" + cleanTextExpr("g.description") + ", ''), '')"
	jobExperienceTextExpr = "COALESCE(" + cleanTextExpr("j.title") + ", '') || ' ' || " + jobDescriptionExpr
	jobSourceExpr         = cleanTextExpr("j.site_aquired_from")
	jobURLExpr            = "COALESCE(NULLIF(" + cleanTextExpr("n.absolute_url") + ", ''), NULLIF(" + cleanTextExpr("g.url") + ", ''), " + cleanTextExpr("j.target_url") + ", '')"
)

// cleanTextExpr is deliberately SQL-only: it keeps raw data intact while
// treating common serialized empty values as an empty string in read paths.
func cleanTextExpr(expression string) string {
	text := "TRIM(CAST(" + expression + " AS TEXT))"
	// COALESCE is required here: SQL CASE falls through to NULL for a genuinely
	// absent column value, and the API intentionally scans these projections
	// into plain Go strings.
	return "COALESCE(CASE WHEN LOWER(" + text + ") IN ('', 'null', 'undefined', '{}', '[]') THEN '' ELSE " + text + " END, '')"
}

type jobQuery struct {
	where []string
	args  []any
}

func newJobQuery(r *http.Request) jobQuery {
	query := jobQuery{where: []string{"1=1"}}
	values := r.URL.Query()

	keyword := strings.TrimSpace(values.Get("q"))
	if keyword == "" {
		keyword = strings.TrimSpace(values.Get("keyword"))
	}
	query.addKeyword(keyword, values.Get("search_scope"))
	query.addLike(jobCompanyExpr, values.Get("company"))
	query.addLike(jobSourceExpr, values.Get("source"))
	query.addLike(jobLocationExpr, values.Get("location"))
	query.addLike(jobWorksiteExpr, values.Get("worksite"))
	query.addLike(jobEmploymentExpr, values.Get("employment_type"))
	query.addLike(jobLanguageExpr, values.Get("language"))
	query.addLike(jobFieldExpr, values.Get("job_field"))
	query.addTextTerms(jobExperienceTextExpr, seniorityTerms(values.Get("seniority")))
	query.addTextTerms(jobExperienceTextExpr, experienceTerms(values.Get("experience_band")))

	switch values.Get("record_type") {
	case "next":
		query.addClause("n.job_id IS NOT NULL")
	case "google":
		query.addClause("g.job_id IS NOT NULL")
	case "both":
		query.addClause("n.job_id IS NOT NULL AND g.job_id IS NOT NULL")
	}
	switch values.Get("direct_apply") {
	case "true":
		query.addClause("COALESCE(g.direct_apply, 0) = 1")
	case "false":
		query.addClause("COALESCE(g.direct_apply, 0) = 0")
	}
	if values.Get("has_salary") == "true" {
		query.addClause("(TRIM(" + jobMinimumSalaryExpr + ") <> '' OR TRIM(" + jobMaximumSalaryExpr + ") <> '')")
	}
	if values.Get("remote_only") == "true" {
		query.addClause("(LOWER(" + jobWorksiteExpr + ") LIKE '%remote%' OR LOWER(" + jobLocationExpr + ") LIKE '%remote%' OR LOWER(" + jobDescriptionExpr + ") LIKE '%remote%')")
	}
	if values.Get("has_description") == "true" {
		query.addClause("TRIM(" + jobDescriptionExpr + ") <> ''")
	}
	if values.Get("has_company") == "true" {
		query.addClause("TRIM(" + jobCompanyExpr + ") <> ''")
	}
	if values.Get("has_location") == "true" {
		query.addClause("TRIM(" + jobLocationExpr + ") <> ''")
	}
	if value := strings.TrimSpace(values.Get("acquired_after")); value != "" {
		query.addClause("datetime(j.aquired_time) >= datetime(?)", value)
	}
	if value := strings.TrimSpace(values.Get("posted_after")); value != "" {
		query.addClause("datetime("+jobFirstPublishedExpr+") >= datetime(?)", value)
	}
	query.addSalaryBound("n.min_salary", ">=", values.Get("min_salary"))
	query.addSalaryBound("n.max_salary", "<=", values.Get("max_salary"))

	return query
}

func (query *jobQuery) addKeyword(keyword, scope string) {
	if keyword == "" {
		return
	}
	columnsByScope := map[string][]string{
		"title": {
			"j.title", "n.title", "g.title",
		},
		"description": {
			"n.content", "g.description",
		},
		"entry": {
			"j.title", "n.title", "g.title", "n.content", "g.description",
			"n.company_name", "n.meta_company", "g.hiring_organization", "n.location",
			"g.job_location", "g.applicant_location_requirements", "n.meta_worksite",
			"g.job_location_type", "n.meta_job_field", "j.site_aquired_from", "j.target_url",
		},
	}
	columns, ok := columnsByScope[scope]
	if !ok {
		columns = columnsByScope["entry"]
	}
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		parts = append(parts, "LOWER(CAST("+column+" AS TEXT)) LIKE LOWER(?)")
		query.args = append(query.args, "%"+keyword+"%")
	}
	query.where = append(query.where, "("+strings.Join(parts, " OR ")+")")
}

func (query *jobQuery) addLike(expression, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	query.addClause("LOWER(CAST("+expression+" AS TEXT)) LIKE LOWER(?)", "%"+value+"%")
}

func (query *jobQuery) addTextTerms(expression string, terms []string) {
	if len(terms) == 0 {
		return
	}
	parts := make([]string, 0, len(terms))
	for _, term := range terms {
		parts = append(parts, "LOWER("+expression+") LIKE ?")
		query.args = append(query.args, "%"+strings.ToLower(term)+"%")
	}
	query.where = append(query.where, "("+strings.Join(parts, " OR ")+")")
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

func (query *jobQuery) addSalaryBound(column, operator, value string) {
	value = strings.TrimSpace(value)
	number, err := strconv.ParseFloat(value, 64)
	if value == "" || err != nil {
		return
	}
	query.addClause("CAST("+column+" AS REAL) "+operator+" ?", number)
}

func (query *jobQuery) addClause(clause string, args ...any) {
	query.where = append(query.where, clause)
	query.args = append(query.args, args...)
}

func (query jobQuery) whereSQL() string {
	return strings.Join(query.where, " AND ")
}

func pagination(r *http.Request) (page, pageSize int) {
	return boundedIntQuery(r, "page", 1, 1, 1000000),
		boundedIntQuery(r, "page_size", 25, 10, 100)
}

func boundedIntQuery(r *http.Request, name string, fallback, minimum, maximum int) int {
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

func jobSortExpression(value string) string {
	sorts := map[string]string{
		"newest":      "datetime(j.aquired_time) DESC",
		"posted":      "datetime(" + jobFirstPublishedExpr + ") DESC",
		"oldest":      "datetime(j.aquired_time) ASC",
		"title":       "LOWER(j.title) ASC",
		"company":     "LOWER(" + jobCompanyExpr + ") ASC",
		"salary_high": "CAST(n.max_salary AS REAL) DESC",
	}
	if expression, exists := sorts[value]; exists {
		return expression
	}
	return sorts["newest"]
}
