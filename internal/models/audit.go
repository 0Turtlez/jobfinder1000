package models

import "time"

type SiteAuditReport struct {
	URL                string    `json:"url"`
	ScannedAt          time.Time `json:"scanned_at"`
	TotalLinksFound    int       `json:"total_links_found"`
	ApprovedJobsCount  int       `json:"approved_jobs_count"`
	AvgConfidenceScore float64   `json:"avg_confidence_score"`
	HasMultiPages      bool      `json:"has_multi_pages"`
	MultiPageNavigated bool      `json:"multi_page_navigated"`
	IsObfuscatedOrJS   bool      `json:"is_obfuscated_or_js"`
	DiagnosticFlags    []string  `json:"diagnostic_flags"`
}
