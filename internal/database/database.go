package database

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"jobfinder1000/internal/models"
	"strings"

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

	// Set PRAGMA settings
	if _, err = db.Exec("PRAGMA journal_mode = WAL;"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable WAL mode: %w", err)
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

func SaveLinkRecordBatch(db *sql.DB, scoredLinks map[models.Link]int) error {
	if len(scoredLinks) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin link batch transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(insertLinkQuery)
	if err != nil {
		return fmt.Errorf("prepare link insert statement: %w", err)
	}

	defer stmt.Close()

	for link, score := range scoredLinks {
		_, err := stmt.Exec(link.Href, link.Text, link.Signature, score)
		if err != nil {
			return fmt.Errorf("insert link record: %w", err)
		}
	}
	return tx.Commit()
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
		empType := marshalOptionalJSON(g.EmploymentType)
		appLocReq := marshalOptionalJSON(g.ApplicantLocationRequirements)
		jobLoc := marshalOptionalJSON(g.JobLocation)
		hiringOrg := marshalOptionalJSON(g.HiringOrganization)
		identifier := marshalOptionalJSON(g.Identifier)

		_, err = tx.Exec(insertGoogleQuery,
			jobID, g.Context, g.Type, g.ID, g.URL, g.Title, g.Description,
			g.DatePosted, empType, g.DirectApply, g.JobLocationType,
			appLocReq, jobLoc, hiringOrg, identifier,
		)
		if err != nil {
			return fmt.Errorf("failed to insert google data: %v", err)
		}
	}

	// Next data
	n := record.NextData
	if n.Title != "" || n.ID != 0 {
		m := n.Metadata
		nextLoc := marshalOptionalJSON(n.Location)
		billRate := marshalOptionalJSON(m.BillRateRange)

		minSal := formatSalary(m.MinimumSalary)
		maxSal := formatSalary(m.MaximumSalary)

		_, err = tx.Exec(insertNextQuery,
			jobID, n.ID, n.InternalJobID, n.RequisitionID, n.Title, n.CompanyName,
			n.AbsoluteURL, nextLoc, n.UpdatedAt, n.FirstPublished, n.Language,
			n.Content, m.Company, m.WorksiteClassification, m.JobField, minSal, maxSal, billRate,
		)
		if err != nil {
			return fmt.Errorf("failed to insert next data: %v", err)
		}
	}

	return tx.Commit()
}

// marshalOptionalJSON avoids persisting a misleading literal "null" when a
// flexible scraped field is absent. Empty text remains empty so SQLite filters
// and the UI can distinguish it from an actual JSON value.
func marshalOptionalJSON(value any) string {
	if value == nil {
		return ""
	}
	encoded, err := json.Marshal(value)
	if err != nil || string(encoded) == "null" {
		return ""
	}
	return string(encoded)
}

func formatSalary(salary models.Salary) string {
	amount := strings.TrimSpace(fmt.Sprint(salary.Amount))
	if amount == "" || amount == "<nil>" || amount == "null" {
		return ""
	}
	return strings.TrimSpace(amount + " " + salary.Unit)
}

func SaveLinkRecord(db *sql.DB, link models.Link, score int) error {

	_, err := db.Exec(insertLinkQuery, link.Href, link.Text, link.Signature, score)
	if err != nil {
		return fmt.Errorf("failed to insert link data: %v", err)
	}

	return nil
}
