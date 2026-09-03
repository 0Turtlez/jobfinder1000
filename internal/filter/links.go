package filter

import (
	"jobfinder1000/internal/models"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

func FilterLinks(elements []playwright.Locator) []models.Link {
	var links []models.Link

	for _, el := range elements {
		text, _ := el.TextContent()
		href, _ := el.GetAttribute("href")
		class, _ := el.GetAttribute("class")

		text = strings.TrimSpace(text)

		if text == "" || href == "" {
			continue
		}

		sig := strings.TrimSpace(class)
		if sig == "" {
			sig = "classless"
		}

		links = append(
			links,
			models.Link{
				Text:      text,
				Href:      href,
				Signature: sig,
			})
	}
	return links
}
