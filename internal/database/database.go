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

//go:embed init_target_site.sql
var initTargetSiteQuery string

//go:embed update_target_site_status.sql
var updateTargetSiteStatusQuery string

//go:embed insert_site_signature.sql
var insertSiteSignatureQuery string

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

func InitTargetSites(db *sql.DB, targets []string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin init target sites transaction: %w", err)
	}
	defer tx.Rollback()

	// Prepare statement for inserting target sites
	smtmt, err := tx.Prepare(initTargetSiteQuery)
	if err != nil {
		return fmt.Errorf("prepare init target sites statement: %w", err)
	}
	defer smtmt.Close()

	for _, target := range targets {
		_, err := smtmt.Exec(target)
		if err != nil {
			return fmt.Errorf("exec init target site for %s: %w", target, err)
		}
	}

	return tx.Commit()
}

func UpdateSiteStatus(db *sql.DB, targetURL string, status string) error {
	_, err := db.Exec(updateTargetSiteStatusQuery, status, targetURL)
	return err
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

func SaveSiteSignature(db *sql.DB, baseURL, signature string, score int) error {
	_, err := db.Exec(insertSiteSignatureQuery, baseURL, signature, score)
	return err
}

func RecordBlockedDomain(db *sql.DB, domain string, reason string) error {
	_, err := db.Exec(`
		INSERT INTO blocked_domains (domain, reason, blocked_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(domain) DO UPDATE SET reason = excluded.reason, blocked_at = CURRENT_TIMESTAMP
	`, domain, reason)
	return err
}

func LoadBlockedDomains(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`SELECT domain FROM blocked_domains`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	blocked := make(map[string]bool)
	for rows.Next() {
		var domain string
		if err := rows.Scan(&domain); err == nil {
			blocked[domain] = true
		}
	}
	return blocked, rows.Err()
}

func ResetActiveExtractionStates(db *sql.DB) error {
	// Move to seperate sql file later
	_, err := db.Exec(`
		UPDATE extraction_tasks 
		SET status = 'pending', updated_at = CURRENT_TIMESTAMP 
		WHERE status = 'in_progress'
	`)
	return err
}

func SaveExtractionTaskBatch(db *sql.DB, tasks []*models.ExtractTaskData) error {
	if len(tasks) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Move to seperate sql file later
	stmt, err := tx.Prepare(`
		INSERT INTO extraction_tasks (url, base_url, link_text, signature, category, priority, status, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'pending', CURRENT_TIMESTAMP)
		ON CONFLICT(url) DO UPDATE SET
			priority = MAX(extraction_tasks.priority, excluded.priority),
			updated_at = CURRENT_TIMESTAMP
		WHERE extraction_tasks.status != 'completed'
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, t := range tasks {
		_, err := stmt.Exec(t.URL, t.BaseURL, t.Text, t.Signature, t.Category, t.Priority)
		if err != nil {
			return fmt.Errorf("insert extraction task for %s: %w", t.URL, err)
		}
	}
	return tx.Commit()
}

func LoadPendingExtractionTasks(db *sql.DB) ([]models.ExtractTaskData, error) {
	rows, err := db.Query(`
		SELECT url, base_url, link_text, signature, category, priority 
		FROM extraction_tasks 
		WHERE status = 'pending' 
		ORDER BY priority DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []models.ExtractTaskData
	for rows.Next() {
		var t models.ExtractTaskData
		if err := rows.Scan(&t.URL, &t.BaseURL, &t.Text, &t.Signature, &t.Category, &t.Priority); err == nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func UpdateExtractionTaskStatus(db *sql.DB, url string, status string) error {
	_, err := db.Exec(`
		UPDATE extraction_tasks 
		SET status = ?, updated_at = CURRENT_TIMESTAMP 
		WHERE url = ?
	`, status, url)
	return err
}
