package analyzer

import (
	"encoding/csv"
	"fmt"
	"jobfinder1000/internal/models"
	"os"
	"strconv"
	"strings"
	"time"
)

const auditReportFile = "site_scans.csv"

func AppendAuditLog(report models.SiteAuditReport) error {
	fileExists := true
	_, err := os.Stat(auditReportFile)
	if err != nil {
		fileExists = false
	}

	file, err := os.OpenFile(auditReportFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open audit file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)

	if !fileExists {
		header := []string{
			"URL",
			"ScannedAt",
			"TotalLinks",
			"ApprovedJobs",
			"AvgConfidenceScore",
			"HasMultiPages",
			"MultiPageNavigated",
			"IsObfuscatedOrJS",
			"DiagnosticFlags",
		}
		if err := writer.Write(header); err != nil {
			return fmt.Errorf("failed to write audit header: %w", err)
		}
	}

	row := []string{
		report.URL,
		report.ScannedAt.Format(time.RFC3339),
		strconv.Itoa(report.TotalLinksFound),
		strconv.Itoa(report.ApprovedJobsCount),
		fmt.Sprintf("%.2f", report.AvgConfidenceScore),
		strconv.FormatBool(report.HasMultiPages),
		strconv.FormatBool(report.MultiPageNavigated),
		strconv.FormatBool(report.IsObfuscatedOrJS),
		strings.Join(report.DiagnosticFlags, " | "),
	}

	if err := writer.Write(row); err != nil {
		return fmt.Errorf("failed to write audit row: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("failed to flush audit log: %w", err)
	}
	return nil
}

// Likely move to a seperate file
// Loads a list of career sites from csv
func LoadTargetURLs(filePath string) ([]string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(data), "\n")
	var urls []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		trimmed = strings.Trim(trimmed, `"'`+" \t\r")

		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(strings.ToLower(trimmed), "url") {
			continue
		}
		urls = append(urls, trimmed)
	}

	return urls, nil
}
