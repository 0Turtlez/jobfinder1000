package filter

import (
	"database/sql"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/logger"
	"jobfinder1000/internal/models"
	"net/url"
)

const highScoreThreshold = 50

func ProcessAndTrainLinks(db *sql.DB, links []models.Link, baseURL string, reviewer SignatureReviewer) map[models.Link]int {
	scoredLinks := make(map[models.Link]int, len(links))
	memory := loadMemory(db, baseURL)
	seenURLs := make(map[string]struct{}, len(links))

	for _, link := range links {
		fullURL := ResolveAbsoluteURL(baseURL, link.Href)
		if parsed, err := url.Parse(fullURL); err == nil {
			parsed.Fragment = ""
			fullURL = parsed.String()
		}

		if _, seen := seenURLs[fullURL]; seen {
			continue
		}
		seenURLs[fullURL] = struct{}{}
		link.Href = fullURL

		if weight, exists := memory[link.Signature]; exists && weight >= 50 {
			logger.Log.Debug("fast-tracking auto-approved signature %q for %s with score %d", link.Signature, baseURL, weight)
			scoredLinks[link] = weight
			continue
		}

		score := CalculateLinkConfidence(link, memory)

		if _, exists := memory[link.Signature]; exists {
			scoredLinks[link] = score
			continue
		}

		// Don't bother the user with links that are obviously garbage.
		if score <= -100 {
			scoredLinks[link] = score
			continue
		}

		// If no reviewer exists, just use the heuristic score.
		if reviewer == nil {
			scoredLinks[link] = score
			continue
		}

		decision := reviewer(link, score)

		switch decision {
		case SignatureJob:
			memory[link.Signature] = 50
			score += 50

			if err := database.SaveSiteSignature(db, baseURL, link.Signature, 50); err != nil {
				logger.Log.Warn("warning: %v", err)
			}

		case SignatureNotJob:
			memory[link.Signature] = -50
			score -= 50

			if err := database.SaveSiteSignature(db, baseURL, link.Signature, -50); err != nil {
				logger.Log.Warn("warning: %v", err)
			}

		case SignatureSkip:
			// Don't learn anything.
			// Keep the original heuristic score.
		}

		scoredLinks[link] = score
	}

	return scoredLinks
}
