package filter

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/models"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// TODO: seperation of concerns and make less monolithic
func SearchFilteredElements(db *sql.DB, page playwright.Page, elements []models.Link, baseURL string, onSaved func(int)) int {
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

		err = browser.GotoURLDomLoaded(page, targetURL, *playwright.WaitUntilStateDomcontentloaded)
		if err != nil {
			log.Printf("failed to navigate to: %s", targetURL)
			continue
		}

		jobRecord := models.JobRecord{
			AquiredTime:     time.Now(),
			SiteAquiredFrom: baseURL,
			TargetURL:       targetURL,
		}

		// Reorganize this to reduce nesting
		scriptTags, err := page.Locator("script").All()
		if err == nil {
			for i, s := range scriptTags {
				text, _ := s.TextContent()
				text = strings.TrimSpace(text)
				if text == "" {
					continue
				}

				// Push the checks for each into a seperate method
				// Check for google schema
				if strings.Contains(text, `"@context"`) && strings.Contains(text, `JobPosting`) && !strings.Contains(text, `"pageProps"`) {
					var schema models.GoogleJobSchema
					err := json.Unmarshal([]byte(text), &schema)
					if err != nil {
						log.Printf("[Script Tag %d] failed to unmarshal GoogleJobSchema: %v\n", i+1, err)
					} else {
						jobRecord.GoogleJobSchema = schema
						fmt.Printf("[+] successfully unmarshaled Google Job Schema\n")
					}
				}

				// Check for Nextjs data
				if strings.Contains(text, `"pageProps"`) && strings.Contains(text, `"jobListing"`) {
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

		// Some career sites (including EA) do not expose a JobPosting JSON-LD
		// object in a shape we currently understand. The listing page already gave
		// us a useful job title, so preserve the discovered job instead of dropping it.
		if strings.TrimSpace(jobRecord.GoogleJobSchema.Title) == "" && strings.TrimSpace(jobRecord.NextData.Title) == "" {
			fallbackTitle := strings.TrimSpace(link.Text)
			if fallbackTitle == "" {
				if h1 := page.Locator("h1").First(); h1 != nil {
					if text, textErr := h1.TextContent(); textErr == nil {
						fallbackTitle = strings.TrimSpace(text)
					}
				}
			}

			if fallbackTitle != "" {
				jobRecord.GoogleJobSchema = models.GoogleJobSchema{
					Context: "fallback",
					Type:    "JobPosting",
					URL:     targetURL,
					Title:   fallbackTitle,
				}
				log.Printf("[+] using discovered link text as fallback job title: %q", fallbackTitle)
			}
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
