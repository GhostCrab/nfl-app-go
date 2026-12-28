# NFL Parlay Club - Go Edition

A real-time NFL pick'em and parlay scoring web application built with Go, MongoDB, and HTMX. Unlike traditional pick'em pools that score weekly results, NFL Parlay Club implements a unique **daily parlay scoring system** where each day's picks must form a winning parlay (minimum 2 picks, all must win) to earn points. This creates strategic depth as users must balance risk across multiple game days per week—Wednesday, Thursday, Friday, Saturday, Sunday, and Monday games each score independently.

The application features **intelligent pick visibility rules** that reveal opponents' picks at different times based on game schedules (e.g., Thursday 5 PM PT, weekend 10 AM PT, Wednesday at kickoff), preventing early-week information advantages while maintaining competitive transparency. Real-time ESPN API integration keeps scores and odds current, with automated pick reminders ensuring users never miss a game day. Built for performance and reliability with SSE-based live updates, automated backups, and comprehensive analytics tracking every user's parlay success throughout the season.

## 🏈 Features

- **Real-time Game Updates**: Live scores and game status updates via ESPN API
- **Pick Management**: User-friendly interface for making weekly picks
- **Parlay Scoring**: Automatic calculation of parlay scores and club rankings
- **Live Updates**: Server-Sent Events (SSE) with HTMX for real-time UI updates
- **Analytics Dashboard**: Comprehensive statistics and user performance tracking
- **Automated Backups**: Nightly database backups with configurable retention
- **Responsive Design**: Mobile-friendly interface with dark/light theme support

## 🛠️ Technology Stack

- **Backend**: Go 1.25+
- **Database**: MongoDB with authentication
- **Frontend**: Server-side rendered HTML with HTMX
- **Real-time**: Server-Sent Events (SSE)
- **Styling**: CSS with Material Design elements
- **Authentication**: JWT-based sessions
- **Email**: SMTP support for password resets

## 📋 Prerequisites

- Go 1.25 or later
- MongoDB 4.4+ (with authentication configured)
- Access to ESPN API (automatic)
- SMTP server for password-reset and pick-reminder emails. Optional in development. In production, a new database needs it before anyone can sign in ([Database Setup](#database-setup))

## 🚀 Quick Start

### 1. Clone and Build

```bash
git clone <repository-url>
cd nfl-app-go

# Build the application
go build -o nfl-app
```

### 2. Configure Environment

Create a `.env` file in the project root:

```env
# Database Configuration
DB_HOST=your-mongo-host
DB_PORT=27017
DB_USERNAME=your-username
DB_PASSWORD=your-password
DB_NAME=nfl_app

# Server Configuration
SERVER_PORT=8080
USE_TLS=false
BEHIND_PROXY=true
ENVIRONMENT=production

# JWT Secret (CHANGE THIS!)
JWT_SECRET=your-unique-jwt-secret-here

# Email Configuration (in production, needed for the first sign-in to a new database)
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=your-email@gmail.com
SMTP_PASSWORD=your-app-password
FROM_EMAIL=your-email@gmail.com
FROM_NAME=NFL Games

# Application Settings
CURRENT_SEASON=2025
BACKGROUND_UPDATER_ENABLED=true
MOCK_UPDATER_ENABLED=false

# Backup Configuration
BACKUP_ENABLED=true
BACKUP_DIR=./backups
BACKUP_TIME=02:00
BACKUP_RETENTION_DAYS=30

# Logging Configuration (Production)
LOG_LEVEL=info
LOG_FILE=true
LOG_DIR=./logs
```

### 3. Run the Application

```bash
# Development
./nfl-app

# Or with environment variables
DB_PASSWORD=yourpassword ./nfl-app
```

Visit `http://localhost:8080` to access the application.

## 🏗️ Production Deployment

### Deploying to the Pi

From the checkout on the Pi, with the site still running:

```bash
git pull && ./deploy.sh
```

[deploy.sh](deploy.sh) builds the app and its tools, installs them in `/opt/nfl-app`, restarts the service and waits up to a minute for the site to answer. The old version keeps serving until the restart, and a failed build changes nothing. If the new version doesn't answer, the script prints its last log lines and exits 1.

`/opt/nfl-app/.env` stays as it is, unless the checkout has a `.env` of its own, which replaces it. The rest of this section describes what the script sets up.

### Building for Production

```bash
# Build optimized binary
CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o nfl-app

# Or for ARM64 (Raspberry Pi)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-w -s" -o nfl-app
```

### systemd Service Setup

Create `/etc/systemd/system/nfl-app.service`:

```ini
[Unit]
Description=NFL Parlay Club Web Application
After=network.target mongodb.service

[Service]
Type=simple
User=nfl-app
Group=nfl-app
WorkingDirectory=/opt/nfl-app
ExecStart=/opt/nfl-app/nfl-app
Restart=always
RestartSec=10
Environment=GIN_MODE=release

# Security settings
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/nfl-app/backups /opt/nfl-app/logs

[Install]
WantedBy=multi-user.target
```

### Deployment Structure

```
/opt/nfl-app/
├── nfl-app                 # Main executable
├── .env                    # Environment configuration
├── static/                 # Static assets
│   ├── style.css
│   └── favicon.ico
├── templates/              # HTML templates
├── backups/               # Backup directory (auto-created)
├── logs/                  # Log directory with rotation
└── scripts/               # Pre-compiled utility scripts
    ├── restore_backup     # Compiled restore tool
    └── manual_backup      # Compiled backup tool
```

### Service Management

```bash
# Install and start service
sudo systemctl enable nfl-app
sudo systemctl start nfl-app

# Check status
sudo systemctl status nfl-app

# View logs
sudo journalctl -u nfl-app -f

# Restart service
sudo systemctl restart nfl-app
```

## 💾 Backup Management

### Automated Backups

Automated backups run nightly at the configured time (default: 2:00 AM) and include:
- `weekly_picks` collection (all user picks)
- `games` collection (game data and scores)
- Automatic cleanup of backups older than retention period

### Manual Backup Operations

**Create Manual Backup:**
```bash
# From a checkout of the repo
go run ./cmd/manual_backup

# Or if deployed as service
sudo -u nfl-app sh -c 'cd /opt/nfl-app && ./scripts/manual_backup'
```

**Restore from Backup:**
```bash
# Interactive restore tool, from a checkout of the repo
go run ./cmd/restore_backup

# Or if deployed as service (STOP SERVICE FIRST!)
sudo systemctl stop nfl-app
sudo -u nfl-app sh -c 'cd /opt/nfl-app && ./scripts/restore_backup'
sudo systemctl start nfl-app
```

The tools read `.env` from the folder they run in, so on the Pi they run from `/opt/nfl-app`.

### Service Deployment Backup Considerations

When deployed as a systemd service:

1. **Backup Location**: Ensure backup directory has proper permissions
   ```bash
   sudo mkdir -p /opt/nfl-app/backups
   sudo chown nfl-app:nfl-app /opt/nfl-app/backups
   ```

2. **Restore Process**: Always stop the service before restoring
   ```bash
   sudo systemctl stop nfl-app
   # Perform restore
   sudo systemctl start nfl-app
   ```

3. **Script Compilation**: Pre-compile scripts for production
   ```bash
   # Build utility scripts
   go build -o scripts/restore_backup ./cmd/restore_backup
   go build -o scripts/manual_backup ./cmd/manual_backup
   ```

## 🔧 Configuration Reference

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_HOST` | `p5server` | MongoDB hostname |
| `DB_PORT` | `27017` | MongoDB port |
| `DB_USERNAME` | `nflapp` | MongoDB username |
| `DB_PASSWORD` | *(required)* | MongoDB password |
| `DB_NAME` | `nfl_app` | MongoDB database name |
| `DB_TIMEOUT` | `10s` | MongoDB connection timeout (Go duration) |
| `DEVEL_DB_PORT` | *(unset)* | With `ENVIRONMENT=development`, overrides `DB_PORT` |
| `SERVER_PORT` | `8080` | HTTP server port |
| `DEVEL_SERVER_PORT` | *(unset)* | With `ENVIRONMENT=development`, overrides `SERVER_PORT` |
| `SERVER_HOST` | `0.0.0.0` | Address the server listens on |
| `USE_TLS` | `false` | Enable HTTPS |
| `TLS_CERT_FILE` | `server.crt` | TLS certificate, with `USE_TLS=true` |
| `TLS_KEY_FILE` | `server.key` | TLS key, with `USE_TLS=true` |
| `BEHIND_PROXY` | `true` | Running behind reverse proxy. Set `false` for local runs |
| `DEV_SAME_ORIGIN_FRAMES` | `false` | Dev only: pages may be framed by the site itself, so an agent can view one at phone width. `SMOKE_SERVE=1` turns it on. Refused with `BEHIND_PROXY=true` or `USE_TLS=true` |
| `ENVIRONMENT` | `development` | Environment mode. Without a database, `production` exits so systemd restarts it; `development` serves demo mode. Set to `development` explicitly, it also writes password reset links to the log and gives newly seeded members the default password |
| `JWT_SECRET` | *(required)* | JWT signing secret |
| `CURRENT_SEASON` | `2026` | NFL season year |
| `BACKGROUND_UPDATER_ENABLED` | `true` | Poll ESPN for scores and odds |
| `MOCK_UPDATER_ENABLED` | `false` | Fabricate game updates to test the live UI |
| `DISPLAY_ID_TOOLTIPS` | `false` | Show game and pick IDs in tooltips |
| `BACKUP_ENABLED` | `true` | Enable automated backups |
| `BACKUP_DIR` | `./backups` | Backup storage directory |
| `BACKUP_TIME` | `02:00` | Daily backup time (24h format) |
| `BACKUP_RETENTION_DAYS` | `30` | Days to retain backups |
| `LOG_LEVEL` | `debug` | Logging level (debug/info/warn/error; production: info) |
| `LOG_PREFIX` | `nfl-app` | Prefix on every log line |
| `LOG_COLOR` | `true` | Coloured log output |
| `LOG_FILE` | `false` | Enable file logging (production: true) |
| `LOG_DIR` | `./logs` | Log file directory |
| `SMTP_HOST` | *(unset)* | SMTP server. Without it, password-reset and pick-reminder emails are off |
| `SMTP_PORT` | `587` | SMTP port |
| `SMTP_USERNAME` | *(unset)* | SMTP username |
| `SMTP_PASSWORD` | *(unset)* | SMTP password |
| `FROM_EMAIL` | *(unset)* | Sender address for emails |
| `FROM_NAME` | `NFL Games` | Sender name for emails |
| `MCP_DEV_ACCESS` | `false` | Dev only: `/mcp` acts as club member `MCP_DEV_MEMBER_ID` without sign-in. Refused with `BEHIND_PROXY=true` or `USE_TLS=true` |
| `MCP_DEV_MEMBER_ID` | *(unset)* | The club member (user ID) that MCP dev access acts as |
| `MCP_REFRESH_TOKEN_DAYS` | `90` | How many days an agent's refresh token works. Each refresh starts a new one, so an agent used at least this often stays connected |

### Database Setup

The application expects a MongoDB instance with:
- Authentication enabled
- Database named according to `DB_NAME`
- User with read/write permissions
- Collections: `users`, `games`, `weekly_picks`, and `oauth_clients` and `agent_connections` for connected agents

At every start, the app creates any of the club's members missing from `users` (the list is in [services/user_seeder.go](services/user_seeder.go)). Members already there are left alone. The password a new member gets depends on `ENVIRONMENT`:

- **Set to `development`**: `password123`, the same for everyone.
- **Anything else, or not set**: a random password of their own, which is not shown or logged. They set their own through "forgot password" on the login page, which emails them a link. **Without email set up (the `SMTP_*` settings and `FROM_EMAIL`), nobody can sign in to a newly seeded production database.**

## 🔍 Monitoring and Log Management

### Log Configuration

The application supports both console and file logging:

- **Development**: Logs to console only (`LOG_FILE=false`)
- **Production**: Logs to both file and console (`LOG_FILE=true`)

### Log Rotation System

**Automatic Rotation** (Production):
- **File Size**: Logs rotate when they reach 30MB
- **Retention**: Keeps 10 rotated files (~300MB total)
- **Compression**: Old logs are automatically compressed
- **Service Integration**: Rotation triggers graceful log file reopening

**Configuration File**: `/etc/logrotate.d/nfl-app`

### Log Levels
- `debug`: Detailed development information
- `info`: General application information
- `warn`: Warning messages
- `error`: Error messages
- `fatal`: Critical errors that stop the application

### Log File Locations

**Production Deployment**:
```
/opt/nfl-app/logs/
├── nfl-app.log                 # Current log file
├── nfl-app.log-20250928-123456 # Rotated log (compressed)
└── nfl-app.log-20250927-123456.gz
```

### Log Monitoring Commands

```bash
# Monitor live application logs
sudo journalctl -u nfl-app -f

# View log files directly (production)
sudo tail -f /opt/nfl-app/logs/nfl-app.log

# Monitor specific patterns
sudo journalctl -u nfl-app | grep -i backup    # Backup operations
sudo journalctl -u nfl-app | grep -i espn      # ESPN API updates
sudo journalctl -u nfl-app | grep -i sse       # SSE connections
sudo journalctl -u nfl-app | grep -i mongo     # Database operations
sudo journalctl -u nfl-app | grep -i error     # Error messages

# Check log rotation status
sudo logrotate -d /etc/logrotate.d/nfl-app

# Force log rotation (testing)
sudo logrotate -f /etc/logrotate.d/nfl-app
```

### Log Volume Management

**Expected Log Volume**:
- **Normal Operation**: ~5-10MB per day
- **High Activity**: ~20-30MB per day (heavy SSE traffic)
- **Debug Mode**: ~50-100MB per day

**Storage Planning**:
- 10 rotated files × 30MB = ~300MB storage
- Plus current log file = ~330MB total maximum

## 🚨 Security Considerations

1. **Change Default Passwords**: Update all default passwords and JWT secrets. `go run ./cmd/default_passwords` lists the members who still have the default password (`password123`)
2. **TLS Configuration**: Use HTTPS in production with valid certificates
3. **Database Security**: Ensure MongoDB authentication is properly configured
4. **File Permissions**: Restrict access to .env file and backup directory
5. **Network Security**: Use firewall rules to limit access to necessary ports
6. **Regular Updates**: Keep Go runtime and dependencies updated

## 🐛 Troubleshooting

### Common Issues

**Database Connection Failed**
```bash
# Check MongoDB status
sudo systemctl status mongodb

# Verify credentials
mongosh "mongodb://username:password@host:port/database"
```

**Service Won't Start**
```bash
# Check service logs
sudo journalctl -u nfl-app --since="1 hour ago"

# Verify .env file
sudo -u nfl-app cat /opt/nfl-app/.env
```

**Backup Failures**
```bash
# Check disk space
df -h /opt/nfl-app/backups

# Check permissions
sudo -u nfl-app ls -la /opt/nfl-app/backups
```

## 📝 Development

### Local Development Setup

```bash
# Install dependencies
go mod download

# Run in development mode, against the database .env names
ENVIRONMENT=development go run .

# Run with hot reload (requires air), against the same database
ENVIRONMENT=development air
```

**Set `DEVEL_DB_PORT` in a local `.env` to the dev database's port (27018).** Without it, both of these, and the tools under `cmd/`, use `DB_PORT`, and change live data if that is the live database. `SMOKE_SERVE=1 scripts/smoke.sh` always uses port 27018. To use the live database on purpose, for one command:

```bash
# Bash
DEVEL_DB_PORT=27017 go run ./cmd/<tool>

# PowerShell. Without the last part, later commands in that window use the live database too
$env:DEVEL_DB_PORT='27017'; go run ./cmd/<tool>; Remove-Item Env:DEVEL_DB_PORT
```

**To sign in locally**, use a seeded member's email from [services/user_seeder.go](services/user_seeder.go) and the password `password123`. A member gets it when the app creates them with `ENVIRONMENT=development` set, as the `go run .` and `air` commands above and `scripts/smoke.sh` do. In PowerShell, where those two commands don't work as written, put `ENVIRONMENT=development` in the local `.env` instead. A member created without it has a random password: run the app with it set, use "forgot password", and the reset link is printed in the terminal.

### Running tests

```bash
scripts/check.sh    # build, every test package, gofmt, guards
go test ./mcpserver/ -run TestServiceClubData -v   # one package or test
```

Database-backed tests (the `database/mongotest` harness) run against a **persistent local test Mongo**, a single-node replica set you start once and leave running:

```bash
docker run -d --name nfl-test-mongo --restart unless-stopped --hostname nfl-test-mongo -p 27019:27017 -v nfl-test-mongo-data:/data/db --health-cmd 'mongosh --quiet --eval "try { rs.status() } catch (e) { rs.initiate() }"' --health-interval 5s mongo:8.0 --replSet rs0 --bind_ip_all
```

The health check initiates the replica set a few seconds after the first start. Tests find the test Mongo at `mongodb://localhost:27019/?directConnection=true`, or at whatever `NFL_TEST_MONGO_URI` names, never through `DB_*` settings or `.env`. Each test gets its own `nfltest_<random>` database and drops it afterwards, and the harness refuses any other name. Any `go test` run uses it, including a single test; `scripts/check.sh` also prints a `NOTE` when the container isn't reachable. With the container stopped, those tests skip with these instructions, and everything else still passes. No test contacts ESPN or the ops database.

### Connecting an agent

`/mcp` serves club members' agents over MCP (Streamable HTTP). A club member adds `https://<the site's public host>/mcp` as a custom connector in claude.ai, or in any MCP host. The host finds the sign-in server through `/mcp`'s 401, registers itself, and opens the site's login page and then a consent screen naming the agent. Once the member approves, the agent acts as that member, and only that member.

The app is its own OAuth 2.1 server ([agentauth/](agentauth/), [ADR 0001](docs/adr/0001-mcp-served-from-the-app-with-its-own-oauth.md)):

- **Discovery.** Metadata lives at `/.well-known/oauth-protected-resource/mcp` and `/.well-known/oauth-authorization-server`.
- **Sign-in flow.** Dynamic client registration is at `/register`, and the consent screen at `/authorize`. `/token` takes an authorization code with PKCE S256, bound to the `/mcp` resource.
- **Tokens.** Access tokens are opaque and last an hour. `/token` also issues a refresh token, which the host swaps for a new pair when the access token runs out; each refresh token works once and lasts `MCP_REFRESH_TOKEN_DAYS`. Both are stored only as hashes in `agent_connections`, with the connection's last `/mcp` use, and registered hosts live in `oauth_clients`. Replaying an authorization code revokes the connection its first exchange made.
- **Connected agents.** A signed-in member's account page (`/account`, linked from their name in the navigation) lists their agent connections: the agent's name from `oauth_clients`, when it was connected, and when it last used `/mcp`. Each row's Revoke button (`hx-delete`) ends that connection at once, so both its tokens are refused, and leaves the member's browser session alone. A connection whose access and refresh tokens have both expired drops off the list.
- **Cleanup.** `/register` is open to anyone, so once an hour the app deletes registered hosts more than a day old that never got a connection.

URLs are built from the request's Host header. Behind the proxy (`BEHIND_PROXY=true`), `X-Forwarded-Proto: https` makes them https, and `/mcp` turns off the SDK's DNS-rebinding check, which would otherwise refuse cloudflared's localhost requests that carry the public Host header.

### Trying the MCP server locally

Without a token, `/mcp` answers 401 unless dev access is on. To call its tools from Claude Code as one club member without signing in:

```bash
# .env (local only): the server refuses to start with dev access behind the proxy or with TLS
BEHIND_PROXY=false
USE_TLS=false
MCP_DEV_ACCESS=true
MCP_DEV_MEMBER_ID=4   # the club member's user ID

claude mcp add --transport http parlay-club http://localhost:8080/mcp
```

Then ask Claude Code to call `get_today`, `list_games`, `get_my_picks`, `get_club_picks` or `get_standings` (`list_games`, `get_my_picks` and `get_club_picks` take an optional `week`). The write tools are `set_pick` (`game_id`, `pick_type` `spread` or `over_under`, and `side`, a team abbreviation or `over`/`under`) and `remove_pick` (`game_id`, `pick_type`). They act only on games that haven't kicked off, write through the site's own pick path, and store the pick with `source: agent`. The server logs a loud warning while dev access is on. `scripts/smoke.sh` calls each read tool once against the dev database, and each write tool on a game that doesn't exist, so it never writes a pick. `SMOKE_WRITES=1 scripts/smoke.sh` also sets one real over pick on the current week's first unstarted game, checks `get_my_picks` shows it, and puts the member's pick back as it was.

### Building Scripts

```bash
# Build the backup and restore tools (every CLI tool has its own directory under cmd/)
go build -o scripts/restore_backup ./cmd/restore_backup
go build -o scripts/manual_backup ./cmd/manual_backup
```

## 🔄 Annual Season Updates

When transitioning to a new NFL season (e.g., 2026 → 2027), follow these steps:

### Required Updates

1. **Update Environment Configuration** (`.env`):
   ```env
   CURRENT_SEASON=2027
   ```

   No Go source changes: every list of seasons is derived from `CURRENT_SEASON` by `models.SeasonsWithData`, from the first season with data (2023) through the configured one.

2. **Restart the app** so it reads the new `.env` (no rebuild needed):
   ```bash
   sudo systemctl restart nfl-app
   ```

### What Updates Automatically

The following components will automatically use the new season from `CURRENT_SEASON`:
- Analytics season dropdown, and the arrow-key and swipe season navigation on the dashboard and analytics pages
- Club score initialization at startup (every season with data, through the new one)
- The legacy import (`cmd/import_legacy`), which skips any season without a legacy-dbs file
- Game display and odds details pages
- Background game updates and odds enrichment
- Pick reminder emails
- All season-based queries and filters

### Verification Checklist

After updating to a new season:
- [ ] Verify `.env` has correct `CURRENT_SEASON`
- [ ] Test analytics page shows new season in dropdown
- [ ] Check odds updates are working for new season games
- [ ] Verify pick reminders trigger correctly
- [ ] Ensure database has new season's games loaded

## 📜 License

This project is proprietary software. All rights reserved.

## 🤝 Support

For support and questions, check the application logs and configuration settings. The application includes comprehensive logging to help diagnose issues.