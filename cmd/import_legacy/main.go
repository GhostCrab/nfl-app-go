package main

import (
	"log"
	"nfl-app-go/config"
	"nfl-app-go/database"
	"nfl-app-go/models"
	"nfl-app-go/services"
	"os"
	"path/filepath"
	"strconv"
)

func main() {
	log.Println("=== NFL Legacy Data Import ===")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	dbConfig := cfg.ToDatabaseConfig()

	log.Printf("Connecting to MongoDB: %s:%s/%s", dbConfig.Host, dbConfig.Port, dbConfig.Database)

	db, err := database.NewMongoConnection(dbConfig)
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer db.Close()

	// Test the connection
	if err := db.TestConnection(); err != nil {
		log.Fatalf("MongoDB connection test failed: %v", err)
	}

	log.Println("MongoDB connection successful")

	// Create repositories
	gameRepo := database.NewMongoGameRepository(db)
	userRepo := database.NewMongoUserRepository(db)
	weeklyPicksRepo := database.NewMongoWeeklyPicksRepository(db)

	// The import grades the picks of completed games as it stores them
	pickService := services.NewPickService(weeklyPicksRepo, gameRepo, userRepo)
	resultCalcService := services.NewResultCalculationService(weeklyPicksRepo, gameRepo, pickService)
	importService := services.NewLegacyImportService(gameRepo, userRepo, weeklyPicksRepo, resultCalcService)

	// Get current working directory
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get current directory: %v", err)
	}

	// Path to legacy-dbs directory
	legacyDbsPath := filepath.Join(cwd, "legacy-dbs")

	// Check if legacy-dbs directory exists
	if _, err := os.Stat(legacyDbsPath); os.IsNotExist(err) {
		log.Fatalf("Legacy-dbs directory not found at: %s", legacyDbsPath)
	}

	log.Printf("Using legacy-dbs directory: %s", legacyDbsPath)

	// Legacy files are imported for every season with data through CURRENT_SEASON.
	// It is read here, not from cfg, which falls back to a default season: this
	// tool must stop when it is unset.
	currentSeason, err := strconv.Atoi(os.Getenv("CURRENT_SEASON"))
	if err != nil {
		log.Fatalf("CURRENT_SEASON must name the current season (set it in .env): %v", err)
	}

	// First, show what we would import
	log.Println("\n--- ANALYSIS PHASE ---")
	if err := importService.GetImportSummary(legacyDbsPath, currentSeason); err != nil {
		log.Fatalf("Failed to analyze legacy data: %v", err)
	}

	// Ask for confirmation
	log.Println("\n--- IMPORT PHASE ---")
	log.Println("Ready to import legacy data. This will:")
	log.Printf("  1. Import all games with legacy files, %d through %d", models.FirstSeasonWithData, currentSeason)
	log.Println("  2. Import all user picks WITH SEASON TRACKING")
	log.Println("  3. Skip any season whose picks are already stored")
	log.Println()

	// For automation, we'll proceed automatically
	// In production, you might want to add a confirmation prompt

	// Import all legacy data
	if err := importService.ImportAllLegacyData(legacyDbsPath, currentSeason); err != nil {
		log.Fatalf("Failed to import legacy data: %v", err)
	}

	log.Println("\n=== IMPORT COMPLETE ===")
	log.Println("Legacy data has been successfully imported into MongoDB!")
	log.Println("You can now access historical games from the imported seasons.")
}
