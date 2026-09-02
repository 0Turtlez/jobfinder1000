package api

import "net/http"

func (api *API) handleJobs(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	filter := newJobQuery(r)
	var total int64
	countSQL := "SELECT COUNT(*) FROM jobs j" + jobJoins + "WHERE " + filter.whereSQL()
	if err := api.db.QueryRow(countSQL, filter.args...).Scan(&total); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "could not count matching jobs")
		return
	}

	page, pageSize := pagination(r)
	selectSQL := `SELECT
		j.id,
		` + cleanTextExpr("j.title") + `,
		` + jobCompanyExpr + `,
		` + jobSourceExpr + `,
		` + jobURLExpr + `,
		COALESCE(CAST(j.aquired_time AS TEXT), ''),
		` + jobLocationExpr + `,
		` + jobWorksiteExpr + `,
		` + jobEmploymentExpr + `,
		` + jobFirstPublishedExpr + `,
		` + jobUpdatedExpr + `,
		` + jobLanguageExpr + `,
		` + jobFieldExpr + `,
		` + jobMinimumSalaryExpr + `,
		` + jobMaximumSalaryExpr + `,
		COALESCE(g.direct_apply, 0),
		` + jobDescriptionExpr + `,
		CASE
			WHEN n.job_id IS NOT NULL AND g.job_id IS NOT NULL THEN 'Google + Next'
			WHEN n.job_id IS NOT NULL THEN 'Next'
			WHEN g.job_id IS NOT NULL THEN 'Google'
			ELSE 'Job'
		END
		FROM jobs j` + jobJoins + `
		WHERE ` + filter.whereSQL() + `
		ORDER BY ` + jobSortExpression(r.URL.Query().Get("sort")) + `
		LIMIT ? OFFSET ?`

	args := append(append([]any{}, filter.args...), pageSize, (page-1)*pageSize)
	rows, err := api.db.Query(selectSQL, args...)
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
			&job.MaximumSalary, &job.DirectApply, &job.Description, &job.RecordType,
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
		Jobs:       jobs,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	})
}
