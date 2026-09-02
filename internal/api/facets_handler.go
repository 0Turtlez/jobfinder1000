package api

import "net/http"

const facetLimit = 100

func (api *API) handleJobFacets(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	expressions := map[string]string{
		"companies":        jobCompanyExpr,
		"locations":        jobLocationExpr,
		"worksites":        jobWorksiteExpr,
		"employment_types": jobEmploymentExpr,
		"languages":        jobLanguageExpr,
		"job_fields":       jobFieldExpr,
	}
	result := make(map[string][]facetValue, len(expressions)+1)
	for name, expression := range expressions {
		values, err := api.loadFacet(expression, jobJoins, facetLimit)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "could not load filter options")
			return
		}
		result[name] = values
	}

	sources, err := api.loadFacet("j.site_aquired_from", "", facetLimit)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load sources")
		return
	}
	result["sources"] = sources
	writeJSON(w, http.StatusOK, result)
}

func (api *API) loadFacet(expression, joins string, limit int) ([]facetValue, error) {
	query := "SELECT CAST(" + expression + " AS TEXT), COUNT(*) FROM jobs j " + joins +
		" WHERE " + expression + " IS NOT NULL" +
		" AND TRIM(CAST(" + expression + " AS TEXT)) <> ''" +
		" GROUP BY CAST(" + expression + " AS TEXT)" +
		" ORDER BY COUNT(*) DESC, CAST(" + expression + " AS TEXT) ASC LIMIT ?"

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
