#!/bin/bash
# HyperNexus Installer — Works on Linux, macOS, and Windows (via Git Bash/WSL)
# Usage: curl -fsSL https://hypernexus.site/install.sh | bash

set -e

REPO="HyperNexusLLC/HyperNexus"
VERSION="1.0.1"
BASE_URL="https://releases.hypernexus.site/${VERSION}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
YELLOW='\033[1;33m'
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

# Configure Claude Desktop MCP
configure_claude_desktop() {
	local exe_path="$1"
	
	echo -e "${YELLOW}Configuring Claude Desktop...${NC}"
	
	# Detect Claude Desktop config directory
	local claude_config_dir=""
	if [[ "$(uname -s)" == "Darwin" ]]; then
		# macOS
		claude_config_dir="$HOME/Library/Application Support/Claude"
	elif [[ "$(uname -s)" == "Linux" ]]; then
		# Linux
		claude_config_dir="$HOME/.config/claude"
	fi
	
	local claude_config_file="$claude_config_dir/claude_desktop_config.json"
	
	if [ -d "$claude_config_dir" ]; then
		echo -e "  Found Claude Desktop at: ${BLUE}$claude_config_dir${NC}"
		
		# Backup existing config
		if [ -f "$claude_config_file" ]; then
			local backup_file="$claude_config_file.backup.$(date +%Y%m%d-%H%M%S)"
			cp "$claude_config_file" "$backup_file"
			echo -e "  Backed up existing config to: ${BLUE}$backup_file${NC}"
		fi
		
		# Create config directory if it doesn't exist
		mkdir -p "$claude_config_dir"
		
		# Write config with proper JSON
		cat > "$claude_config_file" << EOF
{
  "mcpServers": {
    "hypernexus": {
      "command": "$exe_path",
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
		echo -e "  ${GREEN}✓ Claude Desktop configured${NC}"
		echo -e "    Config: ${BLUE}$claude_config_file${NC}"
	else
		echo -e "  ${YELLOW}⚠ Claude Desktop not found at: $claude_config_dir${NC}"
		echo -e "    Install Claude Desktop from: ${BLUE}https://claude.ai/download${NC}"
	fi
}

# Configure Cursor MCP
configure_cursor() {
	local exe_path="$1"
	
	echo -e "${YELLOW}Configuring Cursor...${NC}"
	
	# Detect Cursor config directory
	local cursor_config_dir=""
	if [[ "$(uname -s)" == "Darwin" ]]; then
		# macOS
		cursor_config_dir="$HOME/Library/Application Support/Cursor/User"
	elif [[ "$(uname -s)" == "Linux" ]]; then
		# Linux
		cursor_config_dir="$HOME/.cursor"
	fi
	
	local cursor_config_file="$cursor_config_dir/mcp.json"
	
	if [ -d "$cursor_config_dir" ]; then
		echo -e "  Found Cursor at: ${BLUE}$cursor_config_dir${NC}"
		
		# Backup existing config
		if [ -f "$cursor_config_file" ]; then
			local backup_file="$cursor_config_file.backup.$(date +%Y%m%d-%H%M%S)"
			cp "$cursor_config_file" "$backup_file"
		fi
		
		# Create config directory if it doesn't exist
		mkdir -p "$cursor_config_dir"
		
		# Write config with proper JSON
		cat > "$cursor_config_file" << EOF
{
  "mcpServers": {
    "hypernexus": {
      "command": "$exe_path",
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
		echo -e "  ${GREEN}✓ Cursor configured${NC}"
	else
		echo -e "  ${YELLOW}⚠ Cursor not found${NC}"
	fi
}

# Configure VS Code MCP
configure_vscode() {
	local exe_path="$1"
	
	echo -e "${YELLOW}Configuring VS Code...${NC}"
	
	# Detect VS Code settings directory
	local vscode_settings_dir=""
	if [[ "$(uname -s)" == "Darwin" ]]; then
		# macOS
		vscode_settings_dir="$HOME/Library/Application Support/Code/User"
	elif [[ "$(uname -s)" == "Linux" ]]; then
		# Linux
		vscode_settings_dir="$HOME/.config/Code/User"
	fi
	
	local vscode_settings_file="$vscode_settings_dir/settings.json"
	
	if [ -d "$vscode_settings_dir" ]; then
		echo -e "  Found VS Code at: ${BLUE}$vscode_settings_dir${NC}"
		
		if [ -f "$vscode_settings_file" ]; then
			# Try to update existing settings
			if command -v jq &>/dev/null; then
				# Use jq if available
				local temp_file=$(mktemp)
				jq --arg cmd "$exe_path" '. + {"mcp.servers": {"hypernexus": {"command": $cmd, "args": ["mcp"]}}}' "$vscode_settings_file" > "$temp_file" 2>/dev/null
				if [ $? -eq 0 ]; then
					mv "$temp_file" "$vscode_settings_file"
					echo -e "  ${GREEN}✓ VS Code configured${NC}"
				else
					rm -f "$temp_file"
					echo -e "  ${YELLOW}⚠ Could not update VS Code settings${NC}"
				fi
			else
				echo -e "  ${YELLOW}⚠ jq not found - skipping VS Code config${NC}"
			fi
		fi
	else
		echo -e "  ${YELLOW}⚠ VS Code not found${NC}"
	fi
}

# Main installation
main() {
	local platform url dest exe_path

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

	# Install Claude Desktop Extension
	echo -e "${YELLOW}Installing Claude Desktop Extension...${NC}"
	local extension_dir=""
	if [[ "$(uname -s)" == "Darwin" ]]; then
		extension_dir="$HOME/Library/Application Support/Claude/extensions/hypernexus"
	elif [[ "$(uname -s)" == "Linux" ]]; then
		extension_dir="$HOME/.config/claude/extensions/hypernexus"
	fi
	
	if [ -n "$extension_dir" ]; then
		mkdir -p "$extension_dir"
		mkdir -p "$extension_dir/skills"
		
		# Download extension files
		local extension_base_url="https://releases.hypernexus.site/$VERSION/extension"
		for file in manifest.json index.js README.md; do
			curl -fsSL "$extension_base_url/$file" -o "$extension_dir/$file" 2>/dev/null || true
		done
		
		# Download skill files
		for file in memory.json memory.js tools.json tools.js cloud.json cloud.js; do
			curl -fsSL "$extension_base_url/skills/$file" -o "$extension_dir/skills/$file" 2>/dev/null || true
		done
		
		echo -e "  ${GREEN}✓ Claude Desktop Extension installed${NC}"
	else
		echo -e "  ${YELLOW}⚠ Claude Desktop not found - skipping extension install${NC}"
	fi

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

	# Determine the installed executable path
	if [[ "$platform" == windows-* ]]; then
		exe_path="$LOCALAPPDATA/HyperNexus/hypernexus.exe"
	else
		exe_path="/usr/local/bin/hypernexus"
		if [ ! -f "$exe_path" ]; then
			exe_path="$HOME/.hypernexus/bin/hypernexus"
		fi
	fi

	# Configure AI clients
	echo ""
	echo -e "${YELLOW}Configuring AI Clients...${NC}"
	configure_claude_desktop "$exe_path"
	configure_cursor "$exe_path"
	configure_vscode "$exe_path"

	echo ""
	echo -e "${GREEN}╔══════════════════════════════════════════╗${NC}"
	echo -e "${GREEN}║   ✅ HyperNexus installed successfully! ║${NC}"
	echo -e "${GREEN}╚══════════════════════════════════════════╝${NC}"
	echo ""
	echo -e "  📁 Install directory: ${BLUE}$CONFIG_DIR${NC}"
	echo -e "  🏢 Corporate mode: ${CYAN}ENABLED${NC}"
	echo -e "  ☁️  Cloud endpoint: ${CYAN}cloud.hypernexus.site${NC}"
	echo -e "  🔄 Auto-update: ${CYAN}ENABLED${NC}"
	echo ""
	echo -e "  ${YELLOW}Next steps:${NC}"
	echo -e "    1. ${WHITE}Restart Claude Desktop to load the MCP server${NC}"
	echo -e "    2. ${WHITE}Open a new terminal (to refresh PATH)${NC}"
	echo -e "    3. ${WHITE}Run 'hypernexus serve' to start the local server${NC}"
	echo -e "    4. ${WHITE}Open http://localhost:7779/dashboard${NC}"
	echo ""
	echo -e "  Pricing: ${CYAN}\$50/seat/year (local + cloud)${NC}"
	echo -e "  ${BLUE}https://cloud.hypernexus.site${NC}"
	echo ""
}

main "$@"
