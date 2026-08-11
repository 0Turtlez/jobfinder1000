package main

import (
	"fmt"
	"jobfinder1000/internal/browser"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/filter"
	"log"
)

func main() {
	pw, browserInstance, page, err := browser.SetUpEngine()
	if err != nil {
		log.Fatalf("failed to setup scraping engine: %v", err)
	}
	defer pw.Stop()
	defer browserInstance.Close()

	db, err := database.InitDB("jobs.db")
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}
	defer db.Close()

	// later get assignment by input
	// Also store to data base to track usage and time and date of used and other important data
	targetURL := "https://www.fastly.com/about/careers/current-openings"

	elements := browser.GotoURLNetIdle(page, targetURL, "a")
	links := filter.FilterLinks(elements)
	scoredLinks := filter.ScoreLinks(links)

	for link, score := range scoredLinks {
		fmt.Printf("[%d]: %.10q\n%q \n%q \n\n", score, link.Text, link.Href, link.Signature)
	}

	// approvedElements := filter.FilterElements(elements)

	// filter.SearchFilteredElements(db, page, approvedElements, targetURL)

	// debug.WriteElementsToFile(approvedElements)
}
