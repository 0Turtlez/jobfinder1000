package models

import "time"

type JobRecord struct {
	// Internal Program Data
	AquiredTime     time.Time `json:"aquired_time"`
	SiteAquiredFrom string    `json:"site_aquired_from"`
	TargetURL       string    `json:"target_url"`

	// Extracted Data
	GoogleJobSchema GoogleJobSchema `json:"google_job_data"`
	NextData        NextJobListing  `json:"next_data"`
}

// === Google Job Schema ===
type GoogleJobSchema struct {
	Context                       string      `json:"@context"`
	Type                          string      `json:"@type"`
	ID                            string      `json:"@id"`
	URL                           string      `json:"url"`
	Title                         string      `json:"title"`
	Description                   string      `json:"description"` // Usually contains the raw HTML description
	DatePosted                    string      `json:"datePosted"`
	EmploymentType                interface{} `json:"employmentType"`
	DirectApply                   bool        `json:"directApply"`
	JobLocationType               string      `json:"jobLocationType"`
	ApplicantLocationRequirements interface{} `json:"applicantLocationRequirements"`
	JobLocation                   interface{} `json:"jobLocation"`
	HiringOrganization            interface{} `json:"hiringOrganization"`
	Identifier                    interface{} `json:"identifier"`
}

// === Next Data ===
type NextDataRoot struct {
	Props struct {
		PageProps struct {
			JobListing NextJobListing `json:"jobListing"`
		} `json:"pageProps"`
	} `json:"props"`
}

type NextJobListing struct {
	ID             int64       `json:"id"`
	InternalJobID  int64       `json:"internal_job_id"`
	RequisitionID  string      `json:"requisition_id"`
	Title          string      `json:"title"`
	CompanyName    string      `json:"company_name"`
	AbsoluteURL    string      `json:"absolute_url"`
	Location       interface{} `json:"location"`
	UpdatedAt      string      `json:"updated_at"`
	FirstPublished string      `json:"first_published"`
	Language       string      `json:"language"`
	Content        string      `json:"content"` // Highly structured HTML content
	Metadata       JobMetadata `json:"metadata"`
}

type JobMetadata struct {
	Company                string      `json:"company"`
	WorksiteClassification string      `json:"worksiteClassification"`
	JobField               string      `json:"jobField"`
	MinimumSalary          Salary      `json:"minimumSalary"`
	MaximumSalary          Salary      `json:"maximumSalary"`
	BillRateRange          interface{} `json:"billRateRange,omitempty"` // Pointer because it can be null
}

type Salary struct {
	Unit   string      `json:"unit"`
	Amount interface{} `json:"amount"` // Kept as string because JSON amounts are sometimes strings (e.g., "23.06")
}
