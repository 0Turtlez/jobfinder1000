package main

import (
	"log"
	"net/http"

	"jobfinder1000/internal/api"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/logger"
	"jobfinder1000/internal/state"
)

func main() {
	// Initialize Logger
	logFile, err := logger.Init("jobfinder.log")
	if err != nil {
		log.Fatalf("failed to initialize logger: %v", err)
	}
	defer logFile.Close()

	// Initialize Database
	db, err := database.InitDB("jobs.db")
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize Shared State
	appState := state.NewAppState()

	// Setup API Router
	router := api.NewRouter(appState, db)

	// Start Server
	addr := "127.0.0.1:8080"
	logger.Log.Info("JobFinder API running on: http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, router))
}
