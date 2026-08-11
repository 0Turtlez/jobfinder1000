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
func SearchFilteredElements(db *sql.DB, page playwright.Page, elements []models.Link, baseURL string) {
	parsedBaseURL, err := url.Parse(baseURL)
	if err != nil {
		log.Printf("failed to parse base URL: %v", err)
	}

	for _, link := range elements {
		parsedHref, err := url.Parse(link.Href)
		if err != nil {
			log.Printf("failed to parse href %q: %v", link.Href, err)
			continue
		}

		targetURL := parsedBaseURL.ResolveReference(parsedHref).String()

		err = browser.GotoURLDomLoaded(page, targetURL, *playwright.WaitUntilStateDomcontentloaded)
		if err != nil {
			log.Printf("failed to navigate to: %s", targetURL)
			continue
		}

		// file, err := os.OpenFile("jobData.json", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		// if err != nil {
		// 	log.Fatalf("failed to create output file: %v", err)
		// }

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

				if strings.Contains(text, `"pageProps"`) && strings.Contains(text, `"jobListing"`) {
					var nextData models.NextDataRoot
					err := json.Unmarshal([]byte(text), &nextData)
					if err != nil {
						log.Printf("[Scrip Tag %d] failed to unmarshal NextData: %v\n", i+1, err)
					} else {
						jobRecord.NextData = nextData.Props.PageProps.JobListing
						log.Printf("[+] successfully unmarshaled Next.js Job Data\n")
					}
				}

			}
		} else {
			log.Printf("faild to get <script> tags: %v\n", err)

		}

		err = database.SaveJobRecord(db, jobRecord)
		if err != nil {
			log.Printf("failed to save job record to SQLite: %v \n", err)
		} else {
			log.Printf("saved job record to SQLite\n")

		}

		// jsonData, err := json.Marshal(jobRecord)
		// if err != nil {
		// 	log.Printf("failed to marshal job record to JSON: %v\n", err)
		// } else {
		// 	_, err := file.Write(append(jsonData, '\n'))
		// 	if err != nil {
		// 		log.Printf("failed to write JSON to file: %V\n", err)
		// 	} else {
		// 		fmt.Printf("sucessfully saved job to record\n")
		// 	}
		// }
		// file.Close()
	}

}
