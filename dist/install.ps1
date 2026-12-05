# HyperNexus Windows Installer
# Usage: irm https://hypernexus.site/install.ps1 | iex

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$Version = "1.0.1"
$BaseUrl = "https://releases.hypernexus.site/$Version"
$InstallDir = "$env:LOCALAPPDATA\HyperNexus"

Write-Host ""
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "   HyperNexus Installer v$Version" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# Step 1: Create install directory
Write-Host "[1/6] Creating install directory..." -ForegroundColor Yellow
if (!(Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
}
Write-Host "  OK: $InstallDir" -ForegroundColor Green

# Step 2: Download binary
Write-Host "[2/6] Downloading HyperNexus..." -ForegroundColor Yellow
$ExePath = "$InstallDir\hypernexus.exe"
$ExeUrl = "$BaseUrl/hypernexus-setup.exe"
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -Uri $ExeUrl -OutFile $ExePath -UseBasicParsing
    Write-Host "  OK: Downloaded hypernexus.exe" -ForegroundColor Green
} catch {
    Write-Host "  FAIL: $_" -ForegroundColor Red
    exit 1
}

# Step 3: Add to PATH
Write-Host "[3/6] Adding to PATH..." -ForegroundColor Yellow
$CurrentPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($CurrentPath -notlike "*$InstallDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$CurrentPath;$InstallDir", "User")
    $env:Path = "$env:Path;$InstallDir"
}
Write-Host "  OK: Added to PATH" -ForegroundColor Green

# Step 4: Run HyperNexus install command to configure Claude Desktop
Write-Host "[4/6] Configuring Claude Desktop..." -ForegroundColor Yellow
try {
    & $ExePath install
    Write-Host "  OK: Claude Desktop configured" -ForegroundColor Green
} catch {
    Write-Host "  WARN: Could not run install command: $_" -ForegroundColor Yellow
    Write-Host "  Falling back to manual configuration..." -ForegroundColor Yellow
    
    # Manual configuration as fallback
    $ClaudeDir = "$env:APPDATA\Claude"
    $ClaudeConfigFile = "$ClaudeDir\claude_desktop_config.json"
    
    if (Test-Path $ClaudeDir) {
        # Backup existing config
        if (Test-Path $ClaudeConfigFile) {
            $BackupFile = "$ClaudeConfigFile.backup.$(Get-Date -Format 'yyyyMMddHHmmss')"
            Copy-Item -Path $ClaudeConfigFile -Destination $BackupFile -Force
        }
        
        # Read existing config or create empty one
        $Config = @{}
        if (Test-Path $ClaudeConfigFile) {
            try {
                $RawContent = Get-Content -Path $ClaudeConfigFile -Raw
                $Config = $RawContent | ConvertFrom-Json
            } catch {
                $Config = [PSCustomObject]@{}
            }
        }
        
        # Ensure mcpServers exists
        if (-not $Config.mcpServers) {
            $Config | Add-Member -NotePropertyName "mcpServers" -NotePropertyValue ([PSCustomObject]@{}) -Force
        }
        
        # Add hypernexus MCP server config
        $HyperNexusConfig = [PSCustomObject]@{
            command = ($ExePath -replace '\\', '/')
            args = @("mcp")
            env = [PSCustomObject]@{
                HN_EDITION = "corporate"
                HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
                HN_UPDATE_URL = "https://releases.hypernexus.site/latest/version.json"
                TORMENTNEXUS_WORKSPACE_ROOT = ($env:USERPROFILE -replace '\\', '/')
            }
        }
        
        $Config.mcpServers | Add-Member -NotePropertyName "hypernexus" -NotePropertyValue $HyperNexusConfig -Force
        
        # Write config
        $Config | ConvertTo-Json -Depth 10 | Set-Content -Path $ClaudeConfigFile -Encoding UTF8 -Force
        Write-Host "  OK: Claude Desktop configured (manual)" -ForegroundColor Green
    } else {
        Write-Host "  SKIP: Claude Desktop not found" -ForegroundColor Yellow
    }
}

if (Test-Path $ClaudeDir) {
    Write-Host "  Found Claude Desktop at: $ClaudeDir" -ForegroundColor Gray
    
    # Create backup of existing config
    if (Test-Path $ClaudeConfigFile) {
        $BackupFile = "$ClaudeConfigFile.backup.$(Get-Date -Format 'yyyyMMddHHmmss')"
        Copy-Item -Path $ClaudeConfigFile -Destination $BackupFile -Force
        Write-Host "  Backed up existing config" -ForegroundColor Gray
    }
    
    # Read existing config or create empty one
    $Config = @{}
    if (Test-Path $ClaudeConfigFile) {
        try {
            $RawContent = Get-Content -Path $ClaudeConfigFile -Raw
            $Config = $RawContent | ConvertFrom-Json
        } catch {
            Write-Host "  Warning: Could not parse existing config, creating new one" -ForegroundColor Yellow
            $Config = [PSCustomObject]@{}
        }
    }
    
    # Ensure mcpServers exists
    if (-not $Config.mcpServers) {
        $Config | Add-Member -NotePropertyName "mcpServers" -NotePropertyValue ([PSCustomObject]@{}) -Force
    }
    
    # Add hypernexus MCP server config
    $HyperNexusConfig = [PSCustomObject]@{
        command = "C:/Users/hyper/AppData/Local/HyperNexus/hypernexus.exe"
        args = @("mcp")
        env = [PSCustomObject]@{
            HN_EDITION = "corporate"
            HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
            HN_UPDATE_URL = "https://releases.hypernexus.site/latest/version.json"
            TORMENTNEXUS_WORKSPACE_ROOT = "C:/Users/hyper/workspace/HyperNexus"
        }
    }
    
    $Config.mcpServers | Add-Member -NotePropertyName "hypernexus" -NotePropertyValue $HyperNexusConfig -Force
    
    # Write config
    $Config | ConvertTo-Json -Depth 10 | Set-Content -Path $ClaudeConfigFile -Encoding UTF8 -Force
    
    Write-Host "  OK: Claude Desktop configured with HyperNexus MCP server" -ForegroundColor Green
} else {
    Write-Host "  SKIP: Claude Desktop not found at $ClaudeDir" -ForegroundColor Yellow
    Write-Host "  Install Claude Desktop from: https://claude.ai/download" -ForegroundColor Gray
}

# Step 5: Install Claude Desktop Extension
Write-Host "[5/6] Installing Claude Desktop Extension..." -ForegroundColor Yellow

$ExtensionDir = "$ClaudeDir\extensions\hypernexus"
if (Test-Path $ClaudeDir) {
    # Create extension directory
    if (!(Test-Path $ExtensionDir)) {
        New-Item -ItemType Directory -Path $ExtensionDir -Force | Out-Null
    }
    
    # Create skills directory
    $SkillsDir = "$ExtensionDir\skills"
    if (!(Test-Path $SkillsDir)) {
        New-Item -ItemType Directory -Path $SkillsDir -Force | Out-Null
    }
    
    # Create manifest.json
    $Manifest = @{
        name = "hypernexus"
        version = "1.0.1"
        description = "HyperNexus - Universal AI Control Plane with persistent memory"
        author = "HyperNexus LLC"
        main = "index.js"
        permissions = @("mcp", "filesystem", "network", "process")
        mcpServer = @{
            command = "C:/Users/hyper/AppData/Local/HyperNexus/hypernexus.exe"
            args = @("mcp")
            env = @{
                HN_EDITION = "corporate"
                HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
            }
        }
        skills = @(
            @{ name = "memory"; description = "Persistent memory across sessions" },
            @{ name = "tools"; description = "38+ AI tool integrations" },
            @{ name = "cloud"; description = "Cloud sync and collaboration" }
        )
    }
    $Manifest | ConvertTo-Json -Depth 10 | Set-Content -Path "$ExtensionDir\manifest.json" -Encoding UTF8 -Force
    
    # Create index.js
    $IndexJs = @'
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
'@
    $IndexJs | Set-Content -Path "$ExtensionDir\index.js" -Encoding UTF8 -Force
    
    # Create memory skill
    $MemorySkill = @'
{
    "name": "memory",
    "version": "1.0.0",
    "description": "Persistent memory across sessions",
    "commands": [
        {
            "name": "memory_save",
            "description": "Save a memory to persistent storage"
        },
        {
            "name": "memory_search",
            "description": "Search memories by query"
        },
        {
            "name": "memory_list",
            "description": "List all memories"
        }
    ]
}
'@
    $MemorySkill | Set-Content -Path "$SkillsDir\memory.json" -Encoding UTF8 -Force
    
    # Create tools skill
    $ToolsSkill = @'
{
    "name": "tools",
    "version": "1.0.0",
    "description": "38+ AI tool integrations",
    "commands": [
        {
            "name": "tool_list",
            "description": "List all available tools"
        },
        {
            "name": "tool_execute",
            "description": "Execute a tool with parameters"
        }
    ]
}
'@
    $ToolsSkill | Set-Content -Path "$SkillsDir\tools.json" -Encoding UTF8 -Force
    
    # Create cloud skill
    $CloudSkill = @'
{
    "name": "cloud",
    "version": "1.0.0",
    "description": "Cloud sync and collaboration",
    "commands": [
        {
            "name": "cloud_sync",
            "description": "Sync local data with cloud"
        },
        {
            "name": "cloud_share",
            "description": "Share context with team members"
        }
    ]
}
'@
    $CloudSkill | Set-Content -Path "$SkillsDir\cloud.json" -Encoding UTF8 -Force
    
    Write-Host "  OK: Extension installed to $ExtensionDir" -ForegroundColor Green
} else {
    Write-Host "  SKIP: Claude Desktop not found" -ForegroundColor Yellow
}

# Step 6: Create config directory and branding
Write-Host "[6/6] Creating config directory..." -ForegroundColor Yellow

$ConfigDir = "$env:USERPROFILE\.hypernexus"
if (!(Test-Path $ConfigDir)) {
    New-Item -ItemType Directory -Path $ConfigDir -Force | Out-Null
}

$Branding = @{
    edition = "hypernexus"
    product_name = "HyperNexus"
    company_name = "HyperNexus Corp"
    cloud_endpoint = "https://cloud.hypernexus.site"
}
$Branding | ConvertTo-Json | Set-Content -Path "$ConfigDir\branding.json" -Encoding UTF8 -Force

Write-Host "  OK: Config directory created" -ForegroundColor Green

# Set environment variables
[Environment]::SetEnvironmentVariable("HN_EDITION", "corporate", "User")
[Environment]::SetEnvironmentVariable("HN_CLOUD_ENDPOINT", "https://cloud.hypernexus.site", "User")

Write-Host ""
Write-Host "========================================" -ForegroundColor Green
Write-Host "   HyperNexus installed successfully!" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Green
Write-Host ""
Write-Host "  Next steps:" -ForegroundColor Yellow
Write-Host "    1. Restart Claude Desktop" -ForegroundColor White
Write-Host "    2. Open new terminal (refresh PATH)" -ForegroundColor White
Write-Host "    3. Run: hypernexus serve" -ForegroundColor White
Write-Host ""
