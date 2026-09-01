package analyzer

import (
	"fmt"
	"jobfinder1000/internal/models"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

func InspectPagination(page playwright.Page) (hasPagination bool, canNavigate bool) {

	// Common selectors, may be another piece of trainable data
	paginationSelectors := []string{
		"a[rel='next']",
		"button[aria-label*='Next']",
		"a[aria-label*='Next']",
		"li.next:not(.disabled) a",
		".pagination .next",
		"[data-testid*='pagination-next']",
		"button:has-text('Next')",
		"a:has-text('Next')",
		"a:has-text('Load More')",
		"button:has-text('Load More')",
	}

	for _, selector := range paginationSelectors {
		loc := page.Locator(selector).First()
		count, err := loc.Count()
		if err != nil || count == 0 {
			continue
		}

		isVisible, _ := loc.IsVisible()
		if !isVisible {
			continue
		}

		hasPagination = true

		isEnabled, _ := loc.IsEnabled()
		if isEnabled {
			canNavigate = true
			break
		}
	}

	return hasPagination, canNavigate
}

func DiagnoseSite(page playwright.Page, rawElements []playwright.Locator, links []models.Link, approvedCount int) (bool, []string) {

	var flags []string
	isObfuscated := false

	// check for iframes
	iframes, _ := page.Locator("iframe").All()
	for _, frame := range iframes {
		src, _ := frame.GetAttribute("src")
		srcLower := strings.ToLower(src)

		if strings.Contains(srcLower, "workday") || strings.Contains(srcLower, "greenhouse") ||
			strings.Contains(srcLower, "lever.co") || strings.Contains(srcLower, "icims") {
			flags = append(flags, fmt.Sprintf("Embedded ATS iframe detected (%s)", src))
			isObfuscated = true
		}
	}

	// check for js
	jsLinkCount := 0
	for _, el := range rawElements {
		href, _ := el.GetAttribute("href")
		hrefTrim := strings.TrimSpace(href)
		if hrefTrim == "#" || strings.HasPrefix(hrefTrim, "javascript:") || hrefTrim == "" {
			jsLinkCount++
		}
	}

	if len(rawElements) > 0 && float64(jsLinkCount)/float64(len(rawElements)) > 0.40 {
		flags = append(flags, fmt.Sprintf("High JS-link ratio (%d/%d links lack static href)", jsLinkCount, len(rawElements)))
		isObfuscated = true
	}

	// Lack of valid links check
	if len(links) == 0 {
		flags = append(flags, "Improper entry point / 0 anchor tags found")
		isObfuscated = true
	} else if approvedCount == 0 && len(links) > 10 {
		flags = append(flags, "Low yield: 0 approved links despite page containing anchors")
	}
	return isObfuscated, flags
}
