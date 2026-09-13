// TODO: this should go into the database.go
package filter

import (
	"database/sql"
	_ "embed"
	"jobfinder1000/internal/logger"
)

//go:embed select_signature_score.sql
var selectSignatureScoreQuery string

// Still need isolate the sql queries so they are not inline
func loadMemory(db *sql.DB, baseURL string) map[string]int {
	memory := make(map[string]int)
	rows, err := db.Query(selectSignatureScoreQuery, baseURL)
	if err != nil {
		return memory
	}
	defer rows.Close()

	for rows.Next() {
		var sig string
		var score int
		if err := rows.Scan(&sig, &score); err != nil {

			memory[sig] = score
		}
	}

	if err := rows.Err(); err != nil {
		logger.Log.Error("error iterating over rowsfor %s: %v", baseURL, err)
	}

	return memory
}
