// default_passwords lists, by name only, the members who still have the
// default password (services.DefaultPassword). It only reads the database.
//
// Stored passwords are bcrypt hashes, so no database query can answer this. A
// member it lists needs a password reset.
//
//	go run ./cmd/default_passwords
package main

import (
	"fmt"
	"log"

	"nfl-app-go/config"
	"nfl-app-go/database"
	"nfl-app-go/logging"
	"nfl-app-go/services"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	// Never the site's log file: the names go to the terminal alone.
	logging.Configure(cfg.ToLoggingConfig())

	db, err := database.NewMongoConnection(cfg.ToDatabaseConfig())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	members, err := database.NewMongoUserRepository(db).GetAllUsers()
	if err != nil {
		log.Fatalf("Failed to read the members: %v", err)
	}

	names := services.MembersWithDefaultPassword(members)
	// Dev and ops hold the same members, so say which one this answers for.
	fmt.Printf("%d of %d members on port %s still have the default password\n", len(names), len(members), cfg.Database.Port)
	for _, name := range names {
		fmt.Println("  " + name)
	}
}
