#!/bin/bash
# HyperNexus Installer — Works on Linux, macOS, and Windows (via Git Bash/WSL)
# Usage: curl -fsSL https://hypernexus.site/install.sh | bash

set -e

REPO="robertpelloni/HyperNexus"
VERSION="1.0.0"
BASE_URL="https://releases.hypernexus.site/${VERSION}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

echo ""
echo -e "${CYAN}╔══════════════════════════════════════════╗${NC}"
echo -e "${CYAN}║   HyperNexus Universal Installer        ║${NC}"
echo -e "${CYAN}║   38 AI Clients • One Command           ║${NC}"
echo -e "${CYAN}╚══════════════════════════════════════════╝${NC}"
echo ""

# Detect platform
detect_platform() {
	local os arch

	case "$(uname -s)" in
	Linux*) os="linux" ;;
	Darwin*) os="darwin" ;;
	CYGWIN* | MINGW* | MSYS*) os="windows" ;;
	*)
		echo -e "${RED}Error: Unsupported platform $(uname -s)${NC}"
		exit 1
		;;
	esac

	case "$(uname -m)" in
	x86_64 | amd64) arch="amd64" ;;
	arm64 | aarch64) arch="arm64" ;;
	*)
		echo -e "${RED}Error: Unsupported architecture $(uname -m)${NC}"
		exit 1
		;;
	esac

	echo "${os}-${arch}"
}

# Get download URL
get_download_url() {
	local platform="$1"

	case "$platform" in
	windows-*)
		echo "${BASE_URL}/hypernexus-setup.exe"
		;;
	darwin-arm64)
		echo "${BASE_URL}/hypernexus-darwin-arm64"
		;;
	darwin-*)
		echo "${BASE_URL}/hypernexus-darwin-amd64"
		;;
	linux-arm64)
		echo "${BASE_URL}/hypernexus-linux-arm64"
		;;
	linux-*)
		echo "${BASE_URL}/hypernexus-linux-amd64"
		;;
	esac
}

# Download file
download() {
	local url="$1"
	local dest="$2"

	if command -v curl &>/dev/null; then
		curl -fsSL -o "$dest" "$url"
	elif command -v wget &>/dev/null; then
		wget -qO "$dest" "$url"
	else
		echo -e "${RED}Error: curl or wget required${NC}"
		exit 1
	fi
}

# Main installation
main() {
	local platform url dest

	platform=$(detect_platform)
	url=$(get_download_url "$platform")

	echo -e "Platform: ${GREEN}${platform}${NC}"
	echo -e "Download: ${BLUE}${url}${NC}"
	echo ""

	# Create temp directory
	local tmpdir
	tmpdir=$(mktemp -d)
	trap 'rm -rf "$tmpdir"' EXIT

	# Determine filename
	if [[ "$platform" == windows-* ]]; then
		dest="${tmpdir}/hypernexus-setup.exe"
	else
		dest="${tmpdir}/hypernexus"
	fi

	# Download
	echo "Downloading HyperNexus..."
	download "$url" "$dest"
	echo -e "${GREEN}Download complete.${NC}"
	echo ""

	# Make executable on Unix
	if [[ "$platform" != windows-* ]]; then
		chmod +x "$dest"
	fi

	# Run installer
	echo "Running installer..."
	echo ""

	if [[ "$platform" == windows-* ]]; then
		# Check if running in Git Bash or WSL
		if command -v cmd.exe &>/dev/null; then
			# Convert to Windows path and run
			local win_dest
			win_dest=$(cygpath -w "$dest" 2>/dev/null || echo "$dest")
			cmd.exe /c "$win_dest" /S
		else
			echo -e "${RED}Error: Please run the .exe installer directly on Windows${NC}"
			echo "Download from: $url"
			exit 1
		fi
	else
		# Run binary installer
		"$dest"
	fi

	# Create config directory and corporate branding
	CONFIG_DIR="$HOME/.hypernexus"
	mkdir -p "$CONFIG_DIR"

	# Write corporate branding config
	cat > "$CONFIG_DIR/branding.json" << 'BRANDING'
{
  "edition": "hypernexus",
  "product_name": "HyperNexus",
  "company_name": "HyperNexus Corp",
  "tray_tooltip": "HyperNexus (Running)",
  "dashboard_title": "HyperNexus Dashboard",
  "cloud_endpoint": "https://cloud.hypernexus.site",
  "config_dir": ".hypernexus",
  "registry_key": "HyperNexus"
}
BRANDING

	# Install auto-updater
	echo "Installing auto-updater..."
	curl -fsSL "https://releases.hypernexus.site/latest/hypernexus-update" -o "$CONFIG_DIR/hypernexus-update" 2>/dev/null || true
	chmod +x "$CONFIG_DIR/hypernexus-update" 2>/dev/null || true

	# Create symlink for updater
	if [ -d "/usr/local/bin" ] && [ -w "/usr/local/bin" ]; then
		ln -sf "$CONFIG_DIR/hypernexus-update" /usr/local/bin/hypernexus-update 2>/dev/null || true
	fi

	# Schedule daily update check (cron)
	if command -v crontab &>/dev/null; then
		(crontab -l 2>/dev/null | grep -v hypernexus-update; echo "0 9 * * * $CONFIG_DIR/hypernexus-update --check >/dev/null 2>&1") | crontab - 2>/dev/null || true
		echo "Daily update check scheduled"
	fi

	# Save current version
	echo "$VERSION" > "$CONFIG_DIR/current_version"

	# Set environment variables for corporate mode
	SHELL_RC="$HOME/.bashrc"
	if [ -f "$HOME/.zshrc" ]; then
		SHELL_RC="$HOME/.zshrc"
	fi

	if ! grep -q "HN_EDITION" "$SHELL_RC" 2>/dev/null; then
		echo '' >> "$SHELL_RC"
		echo '# HyperNexus Corporate Mode' >> "$SHELL_RC"
		echo 'export HN_EDITION="corporate"' >> "$SHELL_RC"
		echo 'export HN_CLOUD_ENDPOINT="https://cloud.hypernexus.site"' >> "$SHELL_RC"
		echo 'export HN_UPDATE_URL="https://releases.hypernexus.site/latest/version.json"' >> "$SHELL_RC"
	fi

	export HN_EDITION="corporate"
	export HN_CLOUD_ENDPOINT="https://cloud.hypernexus.site"
	export HN_UPDATE_URL="https://releases.hypernexus.site/latest/version.json"

	# Configure Claude Desktop MCP
	echo "Configuring Claude Desktop..."
	CLAUDE_CONFIG_DIR="$HOME/.config/claude"
	if [ -d "$HOME/Library/Application Support/Claude" ]; then
		CLAUDE_CONFIG_DIR="$HOME/Library/Application Support/Claude"
	fi
	CLAUDE_CONFIG_FILE="$CLAUDE_CONFIG_DIR/claude_desktop_config.json"
	if [ -d "$CLAUDE_CONFIG_DIR" ]; then
		mkdir -p "$CLAUDE_CONFIG_DIR"
		# Read existing config or create new one
		if [ -f "$CLAUDE_CONFIG_FILE" ]; then
			# Backup existing config
			cp "$CLAUDE_CONFIG_FILE" "$CLAUDE_CONFIG_FILE.bak"
		fi
		# Create or update config with proper JSON
		cat > "$CLAUDE_CONFIG_FILE" << EOF
{
  "mcpServers": {
    "hypernexus": {
      "command": "hypernexus",
      "args": ["mcp"],
      "env": {
        "HN_EDITION": "corporate",
        "HN_CLOUD_ENDPOINT": "https://cloud.hypernexus.site",
        "HN_UPDATE_URL": "https://releases.hypernexus.site/latest/version.json",
        "TORMENTNEXUS_WORKSPACE_ROOT": "$HOME/workspace/HyperNexus"
      }
    }
  }
}
EOF
		echo -e "${GREEN}✓ Claude Desktop configured${NC}"
	else
		echo "⚠ Claude Desktop not found - skipping MCP config"
	fi

	# Configure Cursor MCP
	echo "Configuring Cursor..."
	CURSOR_CONFIG_DIR="$HOME/.cursor"
	if [ -d "$HOME/Library/Application Support/Cursor" ]; then
		CURSOR_CONFIG_DIR="$HOME/Library/Application Support/Cursor/User"
	fi
	CURSOR_CONFIG_FILE="$CURSOR_CONFIG_DIR/mcp.json"
	if [ -d "$CURSOR_CONFIG_DIR" ]; then
		mkdir -p "$CURSOR_CONFIG_DIR"
		cat > "$CURSOR_CONFIG_FILE" << 'MCPCONFIG'
{
  "mcpServers": {
    "hypernexus": {
      "command": "hypernexus",
      "args": ["mcp"],
      "env": {
        "HN_EDITION": "corporate",
        "HN_CLOUD_ENDPOINT": "https://cloud.hypernexus.site",
        "TORMENTNEXUS_WORKSPACE_ROOT": "$HOME/workspace/HyperNexus"
      }
    }
  }
}
MCPCONFIG
		echo -e "${GREEN}✓ Cursor configured${NC}"
	else
		echo "⚠ Cursor not found - skipping MCP config"
	fi

	echo ""
	echo -e "${GREEN}✅ HyperNexus installed successfully!${NC}"
	echo -e "${CYAN}🏢 Corporate mode: ENABLED${NC}"
	echo -e "${CYAN}☁️  Cloud endpoint: cloud.hypernexus.site${NC}"
	echo -e "${CYAN}🔄 Auto-update: ENABLED${NC}"
	echo ""
	echo "   Run 'hypernexus serve' to start the server."
	echo "   Run 'hypernexus-update' to check for updates."
	echo ""
	echo "   Or use npm: npx @hypernexus/install"
	echo ""
}

main "$@"
