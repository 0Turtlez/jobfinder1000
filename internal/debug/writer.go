package debug

import (
	"fmt"
	"jobfinder1000/internal/models"
	"log"
	"os"
)

// Temp function to get valubale elements and write them
func WriteElementsToFile(elements []models.Link) {
	file, err := os.Create("elements.txt")
	if err != nil {
		log.Fatalf("failed to create output file: %v", err)
	}

	defer file.Close()

	for i, el := range elements {
		text := el.Text
		href := el.Href

		line := fmt.Sprintf("[%d] Text: %q | Href: %q\n", i+1, text, href)

		_, err := file.WriteString(line)
		if err != nil {
			log.Printf("failed to write element %d: %v", i+1, err)
		}
	}

	fmt.Println("successfully dumped elements to elements.txt")
}
