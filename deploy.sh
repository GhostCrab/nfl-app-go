#!/bin/bash

# NFL App Deployment Script
# Builds the NFL Parlay Club from this checkout, installs it as a systemd service
# and restarts it. Run it from the checkout, with the site still running:
#
#   git pull && ./deploy.sh
#
# The site stays up on the old version until the restart at the end, so a build
# that fails changes nothing. It exits 1 if the new version doesn't answer.

set -e

# Configuration
APP_NAME="nfl-app"
APP_USER="nfl-app"
DEPLOY_DIR="/opt/nfl-app"
SERVICE_FILE="/etc/systemd/system/nfl-app.service"
BINARY_NAME="nfl-app"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Create application user
create_user() {
    if id "$APP_USER" &>/dev/null; then
        log_info "User $APP_USER already exists"
    else
        log_info "Creating user $APP_USER"
        useradd --system --shell /bin/false --home "$DEPLOY_DIR" --create-home "$APP_USER"
        log_success "User $APP_USER created"
    fi
}

# Build the application
build_app() {
    log_info "Building application..."

    if [ ! -f "main.go" ]; then
        log_error "main.go not found. Run this script from the project root directory."
        exit 1
    fi

    # Build for current architecture
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 /home/ryanp/.local/share/go/bin/go build -ldflags="-w -s" -o "$BINARY_NAME"
    

    if [ ! -f "$BINARY_NAME" ]; then
        log_error "Build failed - binary not created"
        exit 1
    fi

    log_success "Application built successfully"
}

# Build utility scripts
build_scripts() {
    log_info "Building utility scripts..."

    mkdir -p scripts_built

    # A tool that is missing or won't build stops the deploy here (set -e),
    # before anything is copied, so ops never keeps a stale tool unnoticed.
    local tool
    for tool in restore_backup manual_backup; do
        CGO_ENABLED=0 GOARCH=arm64 /home/ryanp/.local/share/go/bin/go build -ldflags="-w -s" -o "scripts_built/$tool" "./cmd/$tool"
        log_success "$tool built"
    done
}

# Create deployment directory structure
create_directories() {
    log_info "Creating deployment directories..."

    # Create main directory
    mkdir -p "$DEPLOY_DIR"

    # Create subdirectories
    mkdir -p "$DEPLOY_DIR/backups"
    mkdir -p "$DEPLOY_DIR/logs"
    mkdir -p "$DEPLOY_DIR/scripts"

    # Set ownership
    chown -R "$APP_USER:$APP_USER" "$DEPLOY_DIR"

    log_success "Deployment directories created"
}

# Copy application files
copy_files() {
    log_info "Copying application files..."

    # Linux won't write to a program that is running, but will rename another
    # file into its place. The running site keeps the old one until it restarts.
    cp "$BINARY_NAME" "$DEPLOY_DIR/$BINARY_NAME.new"
    chmod +x "$DEPLOY_DIR/$BINARY_NAME.new"
    mv -f "$DEPLOY_DIR/$BINARY_NAME.new" "$DEPLOY_DIR/$BINARY_NAME"

    # Mirror these, so a file deleted from the repo leaves the site too. The app
    # loads every template it finds, and an old one can override a new one.
    rsync -r --delete static templates "$DEPLOY_DIR/"
    log_success "Static files and templates copied"

    # Copy built scripts
    if [ -d "scripts_built" ]; then
        cp scripts_built/* "$DEPLOY_DIR/scripts/"
        chmod +x "$DEPLOY_DIR/scripts/"*
        log_success "Utility scripts copied"
    fi

    # Copy .env file if it exists and automatically set production environment
    if [ -f ".env" ]; then
        log_info "Copying .env file to deployment directory"
        cp .env "$DEPLOY_DIR/"

        # Automatically set ENVIRONMENT=production in the deployed copy only
        if grep -q "^ENVIRONMENT=" "$DEPLOY_DIR/.env"; then
            # Replace existing ENVIRONMENT setting in deployed copy
            sed -i 's/^ENVIRONMENT=.*/ENVIRONMENT=production/' "$DEPLOY_DIR/.env"
            log_success "Updated ENVIRONMENT=production in deployed .env (local .env unchanged)"
        else
            # Add ENVIRONMENT=production if not present in deployed copy
            # (newline first: a .env without a final one would join this to its last setting)
            printf '\nENVIRONMENT=production\n' >> "$DEPLOY_DIR/.env"
            log_success "Added ENVIRONMENT=production to deployed .env (local .env unchanged)"
        fi

        chmod 600 "$DEPLOY_DIR/.env"
        log_success ".env file deployed with production environment"
    else
        log_info "No .env in this checkout, so $DEPLOY_DIR/.env stays as it is"
    fi


    # Set ownership
    chown -R "$APP_USER:$APP_USER" "$DEPLOY_DIR"

    log_success "Application files copied"
}

# Create systemd service file
create_service() {
    log_info "Creating systemd service..."

    cat > "$SERVICE_FILE" << EOF
[Unit]
Description=NFL Parlay Club Web Application
After=network.target mongodb.service

[Service]
Type=simple
User=$APP_USER
Group=$APP_USER
WorkingDirectory=$DEPLOY_DIR
ExecStart=$DEPLOY_DIR/$BINARY_NAME
Restart=always
RestartSec=10
Environment=GIN_MODE=release

# Security settings
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$DEPLOY_DIR/backups $DEPLOY_DIR/logs

[Install]
WantedBy=multi-user.target
EOF

    # Reload systemd
    systemctl daemon-reload

    log_success "Systemd service created"
}

# Configure service
configure_service() {
    log_info "Configuring service..."

    # Enable service
    systemctl enable "$APP_NAME"
    log_success "Service enabled for auto-start"
}

# Restart the site on the new version and wait until it answers
restart_service() {
    if [ ! -f "$DEPLOY_DIR/.env" ]; then
        log_warning "Not started: create $DEPLOY_DIR/.env, then run: sudo systemctl start $APP_NAME"
        return
    fi

    local port
    port=$(sed -n 's/^SERVER_PORT=\([0-9]*\).*/\1/p' "$DEPLOY_DIR/.env" | tail -1)
    port=${port:-8080}

    log_info "Restarting the site..."
    systemctl restart "$APP_NAME"

    local i
    for i in $(seq 1 60); do
        if curl -fs -o /dev/null --max-time 5 "http://localhost:$port/login"; then
            log_success "The new version is up on port $port"
            return
        fi
        sleep 1
    done

    log_error "The new version isn't answering on port $port. Its last log lines:"
    journalctl -u "$APP_NAME" -n 30 --no-pager || true
    exit 1
}

# Setup log rotation
setup_log_rotation() {
    log_info "Setting up log rotation..."

    # Copy logrotate configuration
    if [ -f "logrotate.conf" ]; then
        cp logrotate.conf "/etc/logrotate.d/$APP_NAME"
        log_success "Log rotation configured"

        # Test logrotate configuration
        if logrotate -d "/etc/logrotate.d/$APP_NAME" >/dev/null 2>&1; then
            log_success "Log rotation configuration validated"
        else
            log_warning "Log rotation configuration may have issues - check manually"
        fi
    else
        log_warning "logrotate.conf not found - creating basic configuration"

        # Create basic logrotate config
        cat > "/etc/logrotate.d/$APP_NAME" << EOF
$DEPLOY_DIR/logs/*.log {
    size 30M
    rotate 10
    compress
    delaycompress
    missingok
    notifempty
    create 640 $APP_USER $APP_USER
    postrotate
        /bin/systemctl reload-or-restart $APP_NAME >/dev/null 2>&1 || true
    endscript
    copytruncate
    dateext
}
EOF
        log_success "Basic log rotation configuration created"
    fi
}

# Cleanup function
cleanup() {
    log_info "Cleaning up build artifacts..."
    rm -f "$BINARY_NAME"
    rm -rf scripts_built
}

# Main deployment process
main() {
    # Everything below needs root, so ask for it here rather than fail
    if [[ $EUID -ne 0 ]]; then
        exec sudo bash "$0" "$@"
    fi
    cd "$(dirname "$0")"
    local tool
    for tool in rsync curl; do
        command -v "$tool" >/dev/null || { log_error "$tool is needed: sudo apt install $tool"; exit 1; }
    done
    trap cleanup EXIT

    create_user
    build_app
    build_scripts
    create_directories
    copy_files
    create_service
    configure_service
    setup_log_rotation
    restart_service
    log_success "Deployed. Follow the log with: sudo journalctl -u $APP_NAME -f"
}

# Run main function
main "$@"
