#!/bin/bash
# HyperNexus Installer — Works on Linux, macOS, and Windows (via Git Bash/WSL)
# Usage: curl -fsSL https://hypernexus.site/install.sh | bash

set -e

VERSION="1.0.1"
BASE_URL="https://releases.hypernexus.site/${VERSION}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

echo ""
echo -e "${CYAN}========================================${NC}"
echo -e "${CYAN}   HyperNexus Installer v${VERSION}${NC}"
echo -e "${CYAN}========================================${NC}"
echo ""

# Detect platform
detect_platform() {
    local os arch
    case "$(uname -s)" in
        Linux*)  os="linux" ;;
        Darwin*) os="darwin" ;;
        CYGWIN*|MINGW*|MSYS*) os="windows" ;;
        *) echo -e "${RED}Error: Unsupported platform$(NC}"; exit 1 ;;
    esac
    case "$(uname -m)" in
        x86_64|amd64) arch="amd64" ;;
        arm64|aarch64) arch="arm64" ;;
        *) echo -e "${RED}Error: Unsupported architecture${NC}"; exit 1 ;;
    esac
    echo "${os}-${arch}"
}

# Get download URL
get_download_url() {
    local platform="$1"
    case "$platform" in
        windows-*)   echo "${BASE_URL}/hypernexus-setup.exe" ;;
        darwin-arm64) echo "${BASE_URL}/hypernexus-darwin-arm64" ;;
        darwin-*)    echo "${BASE_URL}/hypernexus-darwin-amd64" ;;
        linux-arm64) echo "${BASE_URL}/hypernexus-linux-arm64" ;;
        linux-*)     echo "${BASE_URL}/hypernexus-linux-amd64" ;;
    esac
}

# Download file
download() {
    local url="$1" dest="$2"
    if command -v curl &>/dev/null; then
        curl -fsSL -o "$dest" "$url"
    elif command -v wget &>/dev/null; then
        wget -qO "$dest" "$url"
    else
        echo -e "${RED}Error: curl or wget required${NC}"
        exit 1
    fi
}

# Configure Claude Desktop
configure_claude_desktop() {
    local exe_path="$1"
    
    echo -e "${YELLOW}[4/6] Configuring Claude Desktop...${NC}"
    
    # Detect Claude Desktop config directory
    local claude_config_dir=""
    if [[ "$(uname -s)" == "Darwin" ]]; then
        claude_config_dir="$HOME/Library/Application Support/Claude"
    elif [[ "$(uname -s)" == "Linux" ]]; then
        claude_config_dir="$HOME/.config/claude"
    fi
    
    if [ -d "$claude_config_dir" ]; then
        echo -e "  Found Claude Desktop at: ${claude_config_dir}"
        
        local claude_config_file="$claude_config_dir/claude_desktop_config.json"
        
        # Backup existing config
        if [ -f "$claude_config_file" ]; then
            cp "$claude_config_file" "$claude_config_file.backup.$(date +%Y%m%d%H%M%S)"
            echo -e "  Backed up existing config"
        fi
        
        # Create config directory if needed
        mkdir -p "$claude_config_dir"
        
        # Write MCP server config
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
        echo -e "  ${GREEN}OK: Claude Desktop configured${NC}"
        
        # Install extension
        install_claude_extension "$claude_config_dir"
    else
        echo -e "  ${YELLOW}SKIP: Claude Desktop not found${NC}"
        echo -e "  Install from: https://claude.ai/download"
    fi
}

# Install Claude Desktop extension
install_claude_extension() {
    local claude_config_dir="$1"
    local extension_dir="$claude_config_dir/extensions/hypernexus"
    local skills_dir="$extension_dir/skills"
    
    echo -e "${YELLOW}[5/6] Installing Claude Desktop Extension...${NC}"
    
    # Create directories
    mkdir -p "$extension_dir"
    mkdir -p "$skills_dir"
    
    # Create manifest.json
    cat > "$extension_dir/manifest.json" << 'EOF'
{
  "name": "hypernexus",
  "version": "1.0.1",
  "description": "HyperNexus - Universal AI Control Plane with persistent memory",
  "author": "HyperNexus LLC",
  "main": "index.js",
  "permissions": ["mcp", "filesystem", "network", "process"],
  "skills": [
    {"name": "memory", "description": "Persistent memory across sessions"},
    {"name": "tools", "description": "38+ AI tool integrations"},
    {"name": "cloud", "description": "Cloud sync and collaboration"}
  ]
}
EOF
    
    # Create index.js
    cat > "$extension_dir/index.js" << 'EOF'
// HyperNexus Claude Desktop Extension
const os = require('os');
const path = require('path');
const fs = require('fs');

const CONFIG = {
    name: 'hypernexus',
    version: '1.0.1',
    configDir: path.join(os.homedir(), '.hypernexus')
};

function initialize() {
    if (!fs.existsSync(CONFIG.configDir)) {
        fs.mkdirSync(CONFIG.configDir, { recursive: true });
    }
    console.log('[HyperNexus] Extension initialized');
}

function getInfo() {
    return {
        name: CONFIG.name,
        version: CONFIG.version,
        configDir: CONFIG.configDir
    };
}

module.exports = { initialize, getInfo, CONFIG };
initialize();
EOF
    
    # Create memory skill
    cat > "$skills_dir/memory.json" << 'EOF'
{
    "name": "memory",
    "version": "1.0.0",
    "description": "Persistent memory across sessions",
    "commands": [
        {"name": "memory_save", "description": "Save a memory to persistent storage"},
        {"name": "memory_search", "description": "Search memories by query"},
        {"name": "memory_list", "description": "List all memories"}
    ]
}
EOF
    
    # Create tools skill
    cat > "$skills_dir/tools.json" << 'EOF'
{
    "name": "tools",
    "version": "1.0.0",
    "description": "38+ AI tool integrations",
    "commands": [
        {"name": "tool_list", "description": "List all available tools"},
        {"name": "tool_execute", "description": "Execute a tool with parameters"}
    ]
}
EOF
    
    # Create cloud skill
    cat > "$skills_dir/cloud.json" << 'EOF'
{
    "name": "cloud",
    "version": "1.0.0",
    "description": "Cloud sync and collaboration",
    "commands": [
        {"name": "cloud_sync", "description": "Sync local data with cloud"},
        {"name": "cloud_share", "description": "Share context with team members"}
    ]
}
EOF
    
    echo -e "  ${GREEN}OK: Extension installed to $extension_dir${NC}"
}

# Main installation
main() {
    local platform url dest exe_path

    platform=$(detect_platform)
    url=$(get_download_url "$platform")

    echo -e "Platform: ${GREEN}${platform}${NC}"
    echo -e "Download: ${url}"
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
    echo -e "${YELLOW}[1/6] Downloading HyperNexus...${NC}"
    download "$url" "$dest"
    echo -e "  ${GREEN}OK: Download complete${NC}"

    # Make executable on Unix
    if [[ "$platform" != windows-* ]]; then
        chmod +x "$dest"
    fi

    # Run installer
    echo -e "${YELLOW}[2/6] Running installer...${NC}"
    if [[ "$platform" == windows-* ]]; then
        if command -v cmd.exe &>/dev/null; then
            local win_dest
            win_dest=$(cygpath -w "$dest" 2>/dev/null || echo "$dest")
            cmd.exe /c "$win_dest" /S
        else
            echo -e "${RED}Error: Please run the .exe installer directly on Windows${NC}"
            exit 1
        fi
    else
        "$dest"
    fi
    echo -e "  ${GREEN}OK: Installer complete${NC}"

    # Create config directory
    echo -e "${YELLOW}[3/6] Creating config directory...${NC}"
    CONFIG_DIR="$HOME/.hypernexus"
    mkdir -p "$CONFIG_DIR"

    # Write branding config
    cat > "$CONFIG_DIR/branding.json" << 'EOF'
{
    "edition": "hypernexus",
    "product_name": "HyperNexus",
    "company_name": "HyperNexus Corp",
    "cloud_endpoint": "https://cloud.hypernexus.site"
}
EOF
    echo -e "  ${GREEN}OK: Config directory created${NC}"

    # Set environment variables
    SHELL_RC="$HOME/.bashrc"
    [ -f "$HOME/.zshrc" ] && SHELL_RC="$HOME/.zshrc"

    if ! grep -q "HN_EDITION" "$SHELL_RC" 2>/dev/null; then
        echo '' >> "$SHELL_RC"
        echo '# HyperNexus Corporate Mode' >> "$SHELL_RC"
        echo 'export HN_EDITION="corporate"' >> "$SHELL_RC"
        echo 'export HN_CLOUD_ENDPOINT="https://cloud.hypernexus.site"' >> "$SHELL_RC"
    fi

    export HN_EDITION="corporate"
    export HN_CLOUD_ENDPOINT="https://cloud.hypernexus.site"

    # Determine executable path
    if [[ "$platform" == windows-* ]]; then
        exe_path="$LOCALAPPDATA/HyperNexus/hypernexus.exe"
    else
        exe_path="/usr/local/bin/hypernexus"
        [ ! -f "$exe_path" ] && exe_path="$HOME/.hypernexus/bin/hypernexus"
    fi

    # Configure Claude Desktop
    configure_claude_desktop "$exe_path"

    # Install auto-updater
    echo -e "${YELLOW}[6/6] Installing auto-updater...${NC}"
    curl -fsSL "https://releases.hypernexus.site/latest/hypernexus-update" -o "$CONFIG_DIR/hypernexus-update" 2>/dev/null || true
    chmod +x "$CONFIG_DIR/hypernexus-update" 2>/dev/null || true

    # Schedule daily update check
    if command -v crontab &>/dev/null; then
        (crontab -l 2>/dev/null | grep -v hypernexus-update; echo "0 9 * * * $CONFIG_DIR/hypernexus-update --check >/dev/null 2>&1") | crontab - 2>/dev/null || true
    fi
    echo -e "  ${GREEN}OK: Auto-updater installed${NC}"

    echo ""
    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}   HyperNexus installed successfully!${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo ""
    echo -e "  ${YELLOW}Next steps:${NC}"
    echo -e "    1. Restart Claude Desktop"
    echo -e "    2. Open new terminal (refresh PATH)"
    echo -e "    3. Run: hypernexus serve"
    echo ""
}

main "$@"
