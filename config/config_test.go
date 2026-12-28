package config

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"nfl-app-go/logging"
	"nfl-app-go/models"
)

func validLocalConfig() *Config {
	return &Config{
		Server:   ServerConfig{Port: "8080", UseTLS: false, BehindProxy: false},
		Database: DatabaseConfig{Host: "localhost", Port: "27017", Database: "nfl_app"},
		Auth:     AuthConfig{JWTSecret: "test-secret"},
		App:      AppConfig{CurrentSeason: 2026, IsDevelopment: true},
		MCP:      MCPConfig{RefreshTokenDays: 90},
	}
}

func TestMCPDevAccessIsRefusedOutsideLocalDevelopment(t *testing.T) {
	tests := []struct {
		name        string
		devAccess   bool
		devMember   int
		behindProxy bool
		useTLS      bool
		wantErr     string
	}{
		{name: "off is fine behind the proxy", devAccess: false, devMember: -1, behindProxy: true},
		{name: "on for a local plain-HTTP server", devAccess: true, devMember: 7},
		{name: "member 0 is a real club member", devAccess: true, devMember: 0},
		{name: "on behind the proxy is refused", devAccess: true, devMember: 7, behindProxy: true, wantErr: "BEHIND_PROXY"},
		{name: "on with TLS is refused", devAccess: true, devMember: 7, useTLS: true, wantErr: "USE_TLS"},
		{name: "on without a member is refused", devAccess: true, devMember: -1, wantErr: "MCP_DEV_MEMBER_ID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validLocalConfig()
			cfg.MCP.DevAccess = tt.devAccess
			cfg.MCP.DevMemberID = tt.devMember
			cfg.Server.BehindProxy = tt.behindProxy
			cfg.Server.UseTLS = tt.useTLS
			if tt.useTLS {
				// TLS validation needs cert files; dev access must be refused before that matters.
				cfg.Server.CertFile, cfg.Server.KeyFile = "missing.crt", "missing.key"
			}

			err := cfg.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Validate() = %v, want no error", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() = %v, want an error naming %s", err, tt.wantErr)
			}
		})
	}
}

// Same-origin frames let an agent view a page in a narrow frame while smoke
// serves it; like MCP dev access, they must never reach a public server.
func TestDevSameOriginFramesAreRefusedOutsideLocalDevelopment(t *testing.T) {
	tests := []struct {
		name        string
		behindProxy bool
		useTLS      bool
		wantErr     string
	}{
		{name: "on for a local plain-HTTP server"},
		{name: "on behind the proxy is refused", behindProxy: true, wantErr: "BEHIND_PROXY"},
		{name: "on with TLS is refused", useTLS: true, wantErr: "USE_TLS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validLocalConfig()
			cfg.Server.DevSameOriginFrames = true
			cfg.Server.BehindProxy = tt.behindProxy
			cfg.Server.UseTLS = tt.useTLS
			if tt.useTLS {
				cfg.Server.CertFile, cfg.Server.KeyFile = "missing.crt", "missing.key"
			}

			err := cfg.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Validate() = %v, want no error", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() = %v, want an error naming %s", err, tt.wantErr)
			}
		})
	}
}

// Rolling to a new season is a .env change alone: the configured season joins
// the list of seasons with data without any Go source edit.
func TestANewlyConfiguredSeasonJoinsTheSeasonsWithData(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("USE_TLS", "false")
	t.Setenv("MCP_DEV_ACCESS", "false")
	t.Setenv("CURRENT_SEASON", "2027")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	got := models.SeasonsWithData(cfg.App.CurrentSeason)
	want := []int{2023, 2024, 2025, 2026, 2027}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("seasons with data for CURRENT_SEASON=2027 = %v, want %v", got, want)
	}
}

func TestCurrentSeasonHasNoCeilingButStartsAtTheFirstSeasonWithData(t *testing.T) {
	for _, season := range []int{2023, 2031, 2040} {
		cfg := validLocalConfig()
		cfg.App.CurrentSeason = season
		if err := cfg.Validate(); err != nil {
			t.Errorf("CURRENT_SEASON=%d: Validate() = %v, want no error", season, err)
		}
	}
	cfg := validLocalConfig()
	cfg.App.CurrentSeason = 2022
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "CURRENT_SEASON") {
		t.Errorf("CURRENT_SEASON=2022: Validate() = %v, want an error naming CURRENT_SEASON", err)
	}
}

func TestAgentRefreshTokensMustLiveAtLeastADay(t *testing.T) {
	for _, days := range []int{0, -5} {
		cfg := validLocalConfig()
		cfg.MCP.RefreshTokenDays = days
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "MCP_REFRESH_TOKEN_DAYS") {
			t.Errorf("MCP_REFRESH_TOKEN_DAYS=%d: Validate() = %v, want an error naming it", days, err)
		}
	}
}

// A deployed .env that lost its ENVIRONMENT line falls back to development, and
// a reset link in the live log would let its reader set a member's password.
func TestResetLinksAreLoggedOnlyWhenDevelopmentIsSetExplicitly(t *testing.T) {
	onlyWhenDevelopmentIsSetExplicitly(t, "links logged", func(app AppConfig) bool { return app.LogResetLinks })
}

// The default password is in the public repo, so a live site that lost the
// setting must not give it to a member it creates.
func TestTheDefaultPasswordIsSeededOnlyWhenDevelopmentIsSetExplicitly(t *testing.T) {
	onlyWhenDevelopmentIsSetExplicitly(t, "default password seeded", func(app AppConfig) bool { return app.SeedDefaultPassword })
}

func onlyWhenDevelopmentIsSetExplicitly(t *testing.T, name string, setting func(AppConfig) bool) {
	t.Helper()
	for environment, want := range map[string]bool{"development": true, "Development": true, "production": false, "": false} {
		t.Setenv("ENVIRONMENT", environment)
		t.Setenv("USE_TLS", "false")
		t.Setenv("MCP_DEV_ACCESS", "false")
		t.Setenv("JWT_SECRET", "test-jwt-secret")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("ENVIRONMENT=%q: %v", environment, err)
		}
		if got := setting(cfg.App); got != want {
			t.Errorf("ENVIRONMENT=%q: %s %v; want %v", environment, name, got, want)
		}
	}
}

// The parser's error quotes the file, and the file holds every secret.
func TestAnEnvFileThatCannotBeUsedLogsNoneOfItsContents(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string // empty: no file
		want string
	}{
		{"an unclosed quote", "DB_PASSWORD=\"hunter2\n", "not valid"},
		{"a bad name above the secrets", "BAD-NAME=1\nDB_PASSWORD=hunter2\nJWT_SECRET=hunter2\n", "not valid"},
		{"no file", "", "open .env"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if tc.file != "" {
				if err := os.WriteFile(".env", []byte(tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var logged bytes.Buffer
			logging.Configure(logging.Config{Level: "debug", Output: &logged})
			t.Cleanup(func() { logging.Configure(logging.DefaultConfig()) })

			_, err := Load()

			if strings.Contains(logged.String(), "hunter2") || (err != nil && strings.Contains(err.Error(), "hunter2")) {
				t.Errorf("a secret got out: logged %q, returned %v", logged.String(), err)
			}
			if !strings.Contains(logged.String(), tc.want) {
				t.Errorf("logged %q; want it to say %q", logged.String(), tc.want)
			}
		})
	}
}
