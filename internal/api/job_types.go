package api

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
	Description    string `json:"description"`
	RecordType     string `json:"record_type"`
}

type jobsResponse struct {
	Jobs       []jobDTO `json:"jobs"`
	Page       int      `json:"page"`
	PageSize   int      `json:"page_size"`
	Total      int64    `json:"total"`
	TotalPages int      `json:"total_pages"`
}

type facetValue struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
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
