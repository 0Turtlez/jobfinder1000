package filter

import (
	"jobfinder1000/internal/models"
	"sync"
)

const memoryFile = "signature_weights.json"

type SignatureDecision string

const (
	SignatureJob    SignatureDecision = "job"
	SignatureNotJob SignatureDecision = "not_job"
	SignatureSkip   SignatureDecision = "skip"
)

type SignatureReviewer func(link models.Link, baseScore int) SignatureDecision

var (
	memoryMu sync.RWMutex
	memory   map[string]int
)
