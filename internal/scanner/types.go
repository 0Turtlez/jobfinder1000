// The goal of scanner should be just to orchestrate the scanning process
package scanner

import (
	"net/url"
	"regexp"
	"strings"

	"jobfinder1000/internal/models"
)

// Move type defs out of scanner, but keep in same package
type siteBatch struct {
	baseURL string
	links   []models.Link
}

type LinkCategory string

const (
	CategoryJobPosting LinkCategory = "job_posting"
	CategoryListing    LinkCategory = "listing"
	CategoryGeneral    LinkCategory = "general"
)

type ExtractTask struct {
	Link     models.Link
	BaseURL  string
	Category LinkCategory
	Priority int
	Index    int
}

type PriorityQueue []*ExtractTask

func (pq PriorityQueue) Len() int { return len(pq) }

func (pq PriorityQueue) Less(i, j int) bool {
	return pq[i].Priority > pq[j].Priority
}
func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].Index = i
	pq[j].Index = j
}
func (pq *PriorityQueue) Push(x any) {
	n := len(*pq)
	item := x.(*ExtractTask)
	item.Index = n
	*pq = append(*pq, item)
}
func (pq *PriorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil // avoid memory leak
	*pq = old[0 : n-1]
	return item
}

var jobIDRegex = regexp.MustCompile(`\d{4,}|[a-f0-9]{8}-[a-f0-9]{4}`)

// Look at the strikes system too to see if we can use that to help with the categorization of links. If a site has a lot of strikes, it might be a sign that it's not a good source for job postings. We could potentially lower the priority of links from such sites.
func categorizeLink(link models.Link) (LinkCategory, int) {
	hrefLower := strings.ToLower(link.Href)
	textLower := strings.ToLower(link.Text)

	// Pull the from the value from jobs.score; -100 to 75
	// This is probably not the best way to do this, but it works for now
	// But also it could be rewrittne to support a priority checking system
	isDirectJob := strings.Contains(hrefLower, "/job/") ||
		strings.Contains(hrefLower, "/jobs/") ||
		strings.Contains(textLower, "/requisition/") ||
		strings.Contains(textLower, "/posting/")

	hasID := jobIDRegex.MatchString(hrefLower)

	// Tier 1: Direct job postings
	if isDirectJob || hasID {
		priority := 100
		if hasID {
			priority += 50
		}
		return CategoryJobPosting, priority
	}

	// Tier 2: career index / listing links
	if strings.Contains(hrefLower, "career") ||
		strings.Contains(hrefLower, "position") ||
		strings.Contains(hrefLower, "opening") ||
		strings.Contains(textLower, "apply") ||
		strings.Contains(textLower, "view job") {
		return CategoryListing, 50
	}

	// Tier 3: General Links
	return CategoryGeneral, 10
}

// Decide if this needs kept
func displaySite(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		return strings.Title(parts[len(parts)-2])
	}
	return host
}
