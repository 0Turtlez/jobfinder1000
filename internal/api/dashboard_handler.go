package api

import "net/http"

func (api *API) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	statsSQL := `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN datetime(j.aquired_time) >= datetime('now', 'start of day') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN datetime(j.aquired_time) >= datetime('now', '-7 days') THEN 1 ELSE 0 END), 0),
		COUNT(DISTINCT NULLIF(TRIM(` + jobSourceExpr + `), '')),
		COUNT(DISTINCT NULLIF(TRIM(` + jobCompanyExpr + `), '')),
		COALESCE(MAX(CAST(j.aquired_time AS TEXT)), '')
		FROM jobs j` + jobJoins

	var dashboard dashboardResponse
	if err := api.db.QueryRow(statsSQL).Scan(
		&dashboard.TotalJobs,
		&dashboard.JobsToday,
		&dashboard.JobsThisWeek,
		&dashboard.UniqueSources,
		&dashboard.UniqueCompanies,
		&dashboard.LatestAcquired,
	); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load database metrics")
		return
	}

	var err error
	dashboard.Sources, err = api.loadFacet(jobSourceExpr, "", 12)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load source metrics")
		return
	}

	recentSQL := `SELECT
		j.id,
		` + cleanTextExpr("j.title") + `,
		` + jobCompanyExpr + `,
		` + jobSourceExpr + `,
		` + jobURLExpr + `,
		COALESCE(CAST(j.aquired_time AS TEXT), '')
		FROM jobs j` + jobJoins + `
		ORDER BY datetime(j.aquired_time) DESC
		LIMIT 50`

	rows, err := api.db.Query(recentSQL)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not load recent records")
		return
	}
	defer rows.Close()

	dashboard.RecentJobs = []jobDTO{}
	for rows.Next() {
		var job jobDTO
		if err := rows.Scan(
			&job.ID,
			&job.Title,
			&job.Company,
			&job.Source,
			&job.URL,
			&job.Acquired,
		); err != nil {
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
