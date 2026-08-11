package filter

import (
	"bufio"
	"fmt"
	"jobfinder1000/internal/models"
	"os"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

func loadMemory()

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

func ScoreLinks(links []models.Link) map[models.Link]int {
	scoredLinks := make(map[models.Link]int, len(links))

	pastValidClasses := loadPastValidClasses()

	for _, link := range links {

		score := CalculateLinkConfidence(link, pastValidClasses)

		fmt.Printf("[%d]: %s", score, link.Text)

		scoredLinks[link] = score
	}
	return scoredLinks
}

func loadPastValidClasses() map[string]int {
	// Later implements collection and long term storage of classes and other metrics to score the links
	return map[string]int{
		"a": 20,
	}
}

func FilterElements(elements []playwright.Locator) []models.Link {
	// Temp structure for links
	var approvedElements []models.Link

	decisionMemory := make(map[string]bool)
	reader := bufio.NewReader(os.Stdin)

	// Again Temp for link structure
	for _, el := range elements {
		text, _ := el.TextContent()
		href, _ := el.GetAttribute("href")

		// might need more signatures (secondary teritiary signatures)
		class, _ := el.GetAttribute("class")

		text = strings.TrimSpace(text)
		if text == "" || href == "" {
			continue
		}

		sig := strings.TrimSpace(class)
		if sig == "" {
			sig = "classless"
		}

		isApproved, hasSeen := decisionMemory[sig]

		if hasSeen && !isApproved {
			continue
		}

		if hasSeen {
			approvedElements = append(
				approvedElements,
				models.Link{
					Text:      text,
					Href:      href,
					Signature: sig,
				},
			)
			continue
		}

		fmt.Printf("")

		fmt.Printf("\npattern detected\n")
		fmt.Printf("Text: %q\n", text)
		fmt.Printf("Href: %q\n", href)
		fmt.Printf("Class: %q\n", sig)
		fmt.Printf("Is this a valid job link [y/n]")

		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))

		if input == "y" || input == "yes" {
			decisionMemory[sig] = true
			approvedElements = append(
				approvedElements,
				models.Link{
					Text:      text,
					Href:      href,
					Signature: sig,
				},
			)
			fmt.Println("[+] Approved and memorized.")
		} else {
			decisionMemory[sig] = false
			fmt.Println("[-] Rejected and memorized.")
		}

	}
	return approvedElements
}
