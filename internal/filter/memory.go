package filter

import (
	"bufio"
	"encoding/json"
	"fmt"
	"jobfinder1000/internal/models"
	"net/url"
	"os"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

const memoryFile = "signature_weights.json"

type SignatureDecision string

const (
	SignatureJob    SignatureDecision = "job"
	SignatureNotJob SignatureDecision = "not_job"
	SignatureSkip   SignatureDecision = "skip"
)

type SignatureReviewer func(link models.Link, baseScore int) SignatureDecision

func loadMemory() map[string]int {
	memory := make(map[string]int)
	data, err := os.ReadFile(memoryFile)
	if err != nil {
		return memory
	}

	if err := json.Unmarshal(data, &memory); err != nil {
		fmt.Printf("warning: could not parse %s: %v\n", memoryFile, err)
	}
	return memory
}

func saveMemory(memory map[string]int) error {
	data, err := json.MarshalIndent(memory, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal memory: %w", err)
	}

	if err := os.WriteFile(memoryFile, data, 0644); err != nil {
		return fmt.Errorf("write %s: %w", memoryFile, err)
	}
	return nil
}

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

func resolveAbsoluteURL(baseURLstr string, hrefStr string) string {
	base, err := url.Parse(baseURLstr)
	if err != nil {
		return hrefStr
	}

	href, err := url.Parse(hrefStr)
	if err != nil {
		return hrefStr
	}

	return base.ResolveReference(href).String()
}

func ProcessAndTrainLinks(links []models.Link, baseURL string, reviewer SignatureReviewer) map[models.Link]int {
	scoredLinks := make(map[models.Link]int, len(links))
	memory := loadMemory()
	seenURLs := make(map[string]struct{}, len(links))

	for _, link := range links {
		fullURL := resolveAbsoluteURL(baseURL, link.Href)

		if parsed, err := url.Parse(fullURL); err == nil {
			parsed.Fragment = ""
			fullURL = parsed.String()
		}

		if _, seen := seenURLs[fullURL]; seen {
			continue
		}

		seenURLs[fullURL] = struct{}{}
		link.Href = fullURL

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

			if err := saveMemory(memory); err != nil {
				fmt.Printf("warning: %v\n", err)
			}

		case SignatureNotJob:
			memory[link.Signature] = -50
			score -= 50

			if err := saveMemory(memory); err != nil {
				fmt.Printf("warning: %v\n", err)
			}

		case SignatureSkip:
			// Don't learn anything.
			// Keep the original heuristic score.
		}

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
