package database

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"jobfinder1000/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schemaQuery string

//go:embed insert_job.sql
var insertJobsQuery string

//go:embed insert_google_data.sql
var insertGoogleQuery string

//go:embed insert_next_data.sql
var insertNextQuery string

//go:embed insert_link.sql
var insertLinkQuery string

func InitDB(filepath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", filepath)
	if err != nil {
		return nil, err
	}

	if _, err = db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	if _, err = db.Exec("PRAGMA busy_timeout = 5000;"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set sqlite busy timeout: %w", err)
	}

	if _, err = db.Exec(schemaQuery); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize schema: %w", err)
	}

	if err = db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil

}

// TODO: Break up into pieces later for legibillity
func SaveJobRecord(db *sql.DB, record models.JobRecord) error {
	title := record.GoogleJobSchema.Title
	if title == "" {
		title = record.NextData.Title
	}

	if title == "" {
		return fmt.Errorf("no title found for %s, skipping insert", record.TargetURL)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Base job
	var jobID int64
	err = tx.QueryRow(insertJobsQuery,
		record.AquiredTime,
		record.SiteAquiredFrom,
		record.TargetURL,
		title,
	).Scan(&jobID)
	if err != nil {
		return err
	}

	// Google data
	g := record.GoogleJobSchema
	if g.Title != "" || g.URL != "" || g.ID != "" {
		empType, _ := json.Marshal(g.EmploymentType)
		appLocReq, _ := json.Marshal(g.ApplicantLocationRequirements)
		jobLoc, _ := json.Marshal(g.JobLocation)
		hiringOrg, _ := json.Marshal(g.HiringOrganization)
		identifier, _ := json.Marshal(g.Identifier)

		_, err = tx.Exec(insertGoogleQuery,
			jobID, g.Context, g.Type, g.ID, g.URL, g.Title, g.Description,
			g.DatePosted, string(empType), g.DirectApply, g.JobLocationType,
			string(appLocReq), string(jobLoc), string(hiringOrg), string(identifier),
		)
		if err != nil {
			return fmt.Errorf("failed to insert google data: %v", err)
		}
	}

	// Next data
	n := record.NextData
	if n.Title != "" || n.ID != 0 {
		m := n.Metadata
		nextLoc, _ := json.Marshal(n.Location)
		billRate, _ := json.Marshal(m.BillRateRange)

		minSal := fmt.Sprintf("%v %s", m.MinimumSalary.Amount, m.MinimumSalary.Unit)
		maxSal := fmt.Sprintf("%v %s", m.MaximumSalary.Amount, m.MaximumSalary.Unit)

		_, err = tx.Exec(insertNextQuery,
			jobID, n.ID, n.InternalJobID, n.RequisitionID, n.Title, n.CompanyName,
			n.AbsoluteURL, string(nextLoc), n.UpdatedAt, n.FirstPublished, n.Language,
			n.Content, m.Company, m.WorksiteClassification, m.JobField, minSal, maxSal, string(billRate),
		)
		if err != nil {
			return fmt.Errorf("failed to insert next data: %v", err)
		}
	}

	return tx.Commit()
}

func SaveLinkRecord(db *sql.DB, link models.Link, score int) error {

	_, err := db.Exec(insertLinkQuery, link.Href, link.Text, link.Signature, score)
	if err != nil {
		return fmt.Errorf("failed to insert link data: %v", err)
	}

	return nil
}
