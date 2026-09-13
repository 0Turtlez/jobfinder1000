package models

type Link struct {
	Text      string
	Href      string
	Signature string
	Score     int
}

type ExtractTaskData struct {
	URL       string
	BaseURL   string
	Text      string
	Signature string
	Category  string
	Priority  int
}
