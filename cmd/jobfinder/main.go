package main

import (
	"fmt"
	"log"
	"net/http"

	"jobfinder1000/internal/api"
	"jobfinder1000/internal/database"
	"jobfinder1000/internal/state"
)

func main() {
	// 1. Initialize Database
	db, err := database.InitDB("jobs.db")
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// 2. Initialize Shared State
	appState := state.NewAppState()

	// 3. Setup API Router
	router := api.NewRouter(appState, db)

	// 4. Start Server
	addr := "127.0.0.1:8787"
	fmt.Printf("JobFinder API running on: http://%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, router))
}
