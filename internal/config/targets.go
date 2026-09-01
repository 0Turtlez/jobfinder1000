package config

import (
	"os"
	"strings"
)

// LoadTargetURLs reads a list of career sites from a CSV file.
func LoadTargetURLs(filePath string) ([]string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(data), "\n")
	var urls []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		trimmed = strings.Trim(trimmed, `"'`+" \t\r")

		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(strings.ToLower(trimmed), "url") {
			continue
		}
		urls = append(urls, trimmed)
	}

	return urls, nil
}
