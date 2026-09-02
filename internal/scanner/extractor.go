package scanner

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/models"

	"github.com/mxschmitt/playwright-go"
)

// ExtractAndSaveJobs navigates to discovered links, extracts job schema data, and saves it to the database.
func ExtractAndSaveJobs(db *sql.DB, page playwright.Page, elements []models.Link, baseURL string, onSaved func(int)) int {
	savedCount := 0
	parsedBaseURL, err := url.Parse(baseURL)
	if err != nil {
		log.Printf("failed to parse base URL %q: %v", baseURL, err)
		return savedCount
	}

	seenURLs := make(map[string]struct{}, len(elements))

	for _, link := range elements {
		parsedHref, err := url.Parse(link.Href)
		if err != nil {
			log.Printf("failed to parse href %q: %v", link.Href, err)
			continue
		}

		targetURL := parsedBaseURL.ResolveReference(parsedHref).String()
		if parsedTarget, parseErr := url.Parse(targetURL); parseErr == nil {
			parsedTarget.Fragment = ""
			targetURL = parsedTarget.String()
		}

		if _, seen := seenURLs[targetURL]; seen {
			continue
		}
		seenURLs[targetURL] = struct{}{}

		// Updated to use the new browser.Navigate function from our previous refactor
		err = browser.Navigate(page, targetURL)
		if err != nil {
			log.Printf("failed to navigate to: %s", targetURL)
			continue
		}

		jobRecord := models.JobRecord{
			AquiredTime:     time.Now(),
			SiteAquiredFrom: baseURL,
			TargetURL:       targetURL,
		}

		scriptTags, err := page.Locator("script").All()
		if err == nil {
			for i, s := range scriptTags {
				text, _ := s.TextContent()
				text = strings.TrimSpace(text)
				if text == "" {
					continue
				}

				if strings.TrimSpace(jobRecord.GoogleJobSchema.Title) == "" && strings.Contains(text, `JobPosting`) {
					if schema, found := findGoogleJobPosting(text); found {
						jobRecord.GoogleJobSchema = schema
						fmt.Printf("[+] successfully unmarshaled Google Job Schema\n")
					} else if strings.Contains(text, `"@context"`) {
						log.Printf("[Script Tag %d] contained JobPosting but was not a usable job schema\n", i+1)
					}
				}

				if strings.TrimSpace(jobRecord.NextData.Title) == "" && strings.Contains(text, `"pageProps"`) && strings.Contains(text, `"jobListing"`) {
					var nextData models.NextDataRoot
					err := json.Unmarshal([]byte(text), &nextData)
					if err != nil {
						log.Printf("[Script Tag %d] failed to unmarshal NextData: %v\n", i+1, err)
					} else {
						jobRecord.NextData = nextData.Props.PageProps.JobListing
						log.Printf("[+] successfully unmarshaled Next.js Job Data\n")
					}
				}
			}
		} else {
			log.Printf("failed to get <script> tags: %v\n", err)
		}

		if strings.TrimSpace(jobRecord.GoogleJobSchema.Title) == "" && strings.TrimSpace(jobRecord.NextData.Title) == "" {
			log.Printf("skipped non-job page (no supported structured job data): %s", targetURL)
			continue
		}

		err = database.SaveJobRecord(db, jobRecord)
		if err != nil {
			log.Printf("failed to save job record to SQLite: %v \n", err)
		} else {
			log.Printf("saved job record to SQLite\n")
			savedCount++
			if onSaved != nil {
				onSaved(savedCount)
			}
		}
	}
	return savedCount
}

// findGoogleJobPosting accepts the common JSON-LD shapes: a single object, an
// array, or an object containing @graph. A page is only valid when a concrete
// JobPosting with a title can be decoded into our stored schema.
func findGoogleJobPosting(raw string) (models.GoogleJobSchema, bool) {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return models.GoogleJobSchema{}, false
	}
	return googleJobPostingFromValue(value)
}

func googleJobPostingFromValue(value any) (models.GoogleJobSchema, bool) {
	switch current := value.(type) {
	case []any:
		for _, item := range current {
			if schema, found := googleJobPostingFromValue(item); found {
				return schema, true
			}
		}
	case map[string]any:
		if isJobPostingType(current["@type"]) {
			encoded, err := json.Marshal(current)
			if err == nil {
				var schema models.GoogleJobSchema
				if json.Unmarshal(encoded, &schema) == nil && strings.TrimSpace(schema.Title) != "" {
					return schema, true
				}
			}
		}
		for _, child := range current {
			if schema, found := googleJobPostingFromValue(child); found {
				return schema, true
			}
		}
	}
	return models.GoogleJobSchema{}, false
}

func isJobPostingType(value any) bool {
	switch types := value.(type) {
	case string:
		return strings.EqualFold(strings.TrimSpace(types), "JobPosting")
	case []any:
		for _, item := range types {
			if isJobPostingType(item) {
				return true
			}
		}
	}
	return false
}
