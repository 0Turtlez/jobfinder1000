package filter

import (
	"jobfinder1000/internal/models"
	"regexp"
	"strings"
)

var (
	jobIDRegex = regexp.MustCompile(`\d{4,}|[a-f0-9]{8}-[a-f0-9]{4}`)
)

func CalculateLinkConfidence(link models.Link, historicalClasses map[string]int) int {
	hrefLower := strings.ToLower(link.Href)
	// Not really able to find anythign worth text based scoring
	// textLower := strings.ToLower(text)

	// Discard obvious navigation/dead-end links before generic /careers/ scoring.
	// Several career sites expose locale-switcher URLs like /careers/Home?... that
	// otherwise look job-like because their query strings contain long numeric IDs.
	if strings.Contains(hrefLower, "/careers/home") ||
		strings.Contains(hrefLower, "privacy") ||
		strings.Contains(hrefLower, "terms") ||
		strings.Contains(hrefLower, "login") ||
		strings.Contains(hrefLower, "share") ||
		strings.Contains(hrefLower, "youtube") ||
		strings.Contains(hrefLower, "signup") ||
		strings.Contains(hrefLower, "linkedin") {
		return -100
	}

	score := 0

	if strings.Contains(hrefLower, "/job/") ||
		strings.Contains(hrefLower, "/jobs/") ||
		strings.Contains(hrefLower, "/careers/") ||
		strings.Contains(hrefLower, "/requisition/") ||
		strings.Contains(hrefLower, "/postings/") {
		score += 25
	}

	if jobIDRegex.MatchString(hrefLower) {
		score += 50
	}

	if weight, exist := historicalClasses[link.Signature]; exist {
		score += weight
	}

	return score
}
