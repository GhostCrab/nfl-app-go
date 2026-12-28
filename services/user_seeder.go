package services

import (
	"crypto/rand"
	"nfl-app-go/logging"
	"nfl-app-go/models"
	"time"
)

// DefaultPassword is the one members seeded in development start with. A member
// of the live club who still has it needs a reset (cmd/default_passwords lists
// them).
const DefaultPassword = "password123"

// MembersWithDefaultPassword names the members whose password is the default one.
func MembersWithDefaultPassword(members []models.User) []string {
	var names []string
	for _, member := range members {
		if member.CheckPassword(DefaultPassword) {
			names = append(names, member.Name)
		}
	}
	return names
}

// UserSeeder handles seeding the database with initial users
type UserSeeder struct {
	userRepo    UserRepository
	newPassword func() string // called once for each member created
}

// UserSeederOptions is how the site is run, as the seeder needs it.
type UserSeederOptions struct {
	// SeedDefaultPassword gives new members DefaultPassword, so local sign-in
	// works. Never set on the live site: the password is in the public repo.
	SeedDefaultPassword bool
}

// NewUserSeeder creates a new user seeder. Without SeedDefaultPassword, each new
// member gets a random password that nobody is told: they set their own through
// "forgot password".
func NewUserSeeder(userRepo UserRepository, opts UserSeederOptions) *UserSeeder {
	seeder := &UserSeeder{userRepo: userRepo, newPassword: rand.Text}
	if opts.SeedDefaultPassword {
		seeder.newPassword = func() string { return DefaultPassword }
	}
	return seeder
}

// SeedUsers creates the initial users in the database
func (s *UserSeeder) SeedUsers() error {
	// Initial users from the legacy application
	users := []struct {
		ID    int
		Name  string
		Email string
	}{
		{0, "ANDREW", "ackilpatrick@gmail.com"},
		{1, "BARDIA", "bbakhtari@gmail.com"},
		{2, "COOPER", "cooper.kocsis@mattel.com"},
		{3, "MICAH", "micahgoldman@gmail.com"},
		{4, "RYAN", "ryan.pielow@gmail.com"},
		{5, "TJ", "tyerke@yahoo.com"},
		{6, "BRAD", "bradvassar@gmail.com"},
	}

	var existingCount, createdCount int

	for _, userData := range users {
		// Check if user already exists
		existingUser, err := s.userRepo.GetUserByEmail(userData.Email)
		if err == nil && existingUser != nil {
			existingCount++
			continue
		}

		// Create new user
		user := &models.User{
			ID:        userData.ID,
			Name:      userData.Name,
			Email:     userData.Email,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}

		// Hash the password
		if err := user.HashPassword(s.newPassword()); err != nil {
			logging.Errorf("Failed to hash password for %s: %v", userData.Email, err)
			continue
		}

		// Create user in database
		if err := s.userRepo.CreateUser(user); err != nil {
			logging.Errorf("Failed to create user %s: %v", userData.Email, err)
			continue
		}

		logging.Infof("Created user %s (%s) with ID %d", userData.Name, userData.Email, userData.ID)
		createdCount++
	}

	if existingCount > 0 || createdCount > 0 {
		logging.Infof("Completed Seeding Users - %d existing, %d created", existingCount, createdCount)
	}
	return nil
}
