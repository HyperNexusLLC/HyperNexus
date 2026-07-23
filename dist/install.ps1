# HyperNexus Windows Installer
# Usage: irm https://hypernexus.site/install.ps1 | iex

$ErrorActionPreference = "Stop"

$Version = "1.0.1"
$BaseUrl = "https://releases.hypernexus.site/$Version"
$InstallDir = "$env:LOCALAPPDATA\HyperNexus"
$ExeUrl = "$BaseUrl/hypernexus-setup.exe"

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗" -ForegroundColor Cyan
Write-Host "║   HyperNexus Installer                  ║" -ForegroundColor Cyan
Write-Host "║   Universal AI Control Plane             ║" -ForegroundColor Cyan
Write-Host "╚══════════════════════════════════════════╝" -ForegroundColor Cyan
Write-Host ""

# Create install directory
if (!(Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Write-Host "✓ Created $InstallDir" -ForegroundColor Green
}

# Download binary
Write-Host "Downloading HyperNexus..." -ForegroundColor Yellow
$ExePath = "$InstallDir\hypernexus.exe"
try {
    Invoke-WebRequest -Uri $ExeUrl -OutFile $ExePath -UseBasicParsing
    Write-Host "✓ Download complete" -ForegroundColor Green
} catch {
    Write-Host "✗ Download failed: $_" -ForegroundColor Red
    Write-Host ""
    Write-Host "Download manually from: $ExeUrl" -ForegroundColor Yellow
    exit 1
}

# Add to PATH
$CurrentPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($CurrentPath -notlike "*$InstallDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$CurrentPath;$InstallDir", "User")
    $env:Path = "$env:Path;$InstallDir"
    Write-Host "✓ Added to PATH" -ForegroundColor Green
}

# Create config directory and branding
$ConfigDir = "$env:USERPROFILE\.hypernexus"
if (!(Test-Path $ConfigDir)) {
    New-Item -ItemType Directory -Path $ConfigDir -Force | Out-Null
    Write-Host "✓ Created $ConfigDir" -ForegroundColor Green
}

# Write corporate branding config
$BrandingJson = @{
    edition        = "hypernexus"
    product_name   = "HyperNexus"
    company_name   = "HyperNexus Corp"
    tray_tooltip   = "HyperNexus (Running)"
    dashboard_title = "HyperNexus Dashboard"
    cloud_endpoint = "https://cloud.hypernexus.site"
    config_dir     = ".hypernexus"
    registry_key   = "HyperNexus"
} | ConvertTo-Json
Set-Content -Path "$ConfigDir\branding.json" -Value $BrandingJson
Write-Host "✓ Corporate branding configured" -ForegroundColor Green

# Download auto-updater
Write-Host "Installing auto-updater..." -ForegroundColor Yellow
$UpdaterUrl = "https://releases.hypernexus.site/latest/hypernexus-update.ps1"
try {
    Invoke-WebRequest -Uri $UpdaterUrl -OutFile "$InstallDir\hypernexus-update.ps1" -UseBasicParsing
    Write-Host "✓ Auto-updater installed" -ForegroundColor Green
} catch {
    Write-Host "⚠ Could not install auto-updater" -ForegroundColor Yellow
}

# Create auto-update scheduled task
$TaskAction = "powershell.exe -ExecutionPolicy Bypass -File `"$InstallDir\hypernexus-update.ps1`" -Check"
$TaskTrigger = New-ScheduledTaskTrigger -Daily -At 9am
$TaskSettings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName "HyperNexusUpdateCheck" -Action $TaskAction -Trigger $TaskTrigger -Settings $TaskSettings -Description "Checks for HyperNexus updates" -Force | Out-Null
Write-Host "✓ Daily update check scheduled" -ForegroundColor Green

# Save current version
$Version | Out-File -FilePath "$InstallDir\current_version" -NoNewline -Encoding utf8

# Install Claude Desktop Extension
Write-Host "Installing Claude Desktop Extension..." -ForegroundColor Yellow
$ExtensionDir = "$env:APPDATA\Claude\extensions\hypernexus"
if (!(Test-Path $ExtensionDir)) {
    New-Item -ItemType Directory -Path $ExtensionDir -Force | Out-Null
}

# Download extension files
$ExtensionBaseUrl = "https://releases.hypernexus.site/$Version/extension"
$ExtensionFiles = @("manifest.json", "index.js", "README.md")
foreach ($File in $ExtensionFiles) {
    try {
        Invoke-WebRequest -Uri "$ExtensionBaseUrl/$File" -OutFile "$ExtensionDir\$File" -UseBasicParsing
    } catch {
        Write-Host "  ⚠ Could not download $File" -ForegroundColor Yellow
    }
}

# Create skills directory
$SkillsDir = "$ExtensionDir\skills"
if (!(Test-Path $SkillsDir)) {
    New-Item -ItemType Directory -Path $SkillsDir -Force | Out-Null
}

# Download skill files
$SkillFiles = @("memory.json", "memory.js", "tools.json", "tools.js", "cloud.json", "cloud.js")
foreach ($File in $SkillFiles) {
    try {
        Invoke-WebRequest -Uri "$ExtensionBaseUrl/skills/$File" -OutFile "$SkillsDir\$File" -UseBasicParsing
    } catch {
        Write-Host "  ⚠ Could not download $File" -ForegroundColor Yellow
    }
}

Write-Host "✓ Claude Desktop Extension installed" -ForegroundColor Green

# Set environment variables for corporate mode
[Environment]::SetEnvironmentVariable("HN_EDITION", "corporate", "User")
[Environment]::SetEnvironmentVariable("HN_CLOUD_ENDPOINT", "https://cloud.hypernexus.site", "User")
[Environment]::SetEnvironmentVariable("HN_UPDATE_URL", "https://releases.hypernexus.site/latest/version.json", "User")
$env:HN_EDITION = "corporate"
$env:HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
$env:HN_UPDATE_URL = "https://releases.hypernexus.site/latest/version.json"
Write-Host "✓ Corporate mode enabled" -ForegroundColor Green

# Configure Claude Desktop MCP
Write-Host ""
Write-Host "Configuring AI Clients..." -ForegroundColor Yellow

# Claude Desktop
$ClaudeConfigDir = "$env:APPDATA\Claude"
$ClaudeConfigFile = "$ClaudeConfigDir\claude_desktop_config.json"

if (Test-Path $ClaudeConfigDir) {
    Write-Host "  Found Claude Desktop at: $ClaudeConfigDir" -ForegroundColor Gray
    
    # Backup existing config
    if (Test-Path $ClaudeConfigFile) {
        $BackupFile = "$ClaudeConfigFile.backup.$(Get-Date -Format 'yyyyMMdd-HHmmss')"
        Copy-Item -Path $ClaudeConfigFile -Destination $BackupFile -Force
        Write-Host "  Backed up existing config to: $BackupFile" -ForegroundColor Gray
    }
    
    # Read existing config or create new one
    $ExistingConfig = @{}
    if (Test-Path $ClaudeConfigFile) {
        try {
            $Content = Get-Content -Path $ClaudeConfigFile -Raw -ErrorAction Stop
            $ExistingConfig = $Content | ConvertFrom-Json -ErrorAction Stop
            Write-Host "  Loaded existing config" -ForegroundColor Gray
        } catch {
            Write-Host "  ⚠ Could not parse existing config, creating new one" -ForegroundColor Yellow
            $ExistingConfig = [PSCustomObject]@{}
        }
    }
    
    # Create MCP server config with proper JSON escaping
    $McpServer = [PSCustomObject]@{
        command = ($ExePath -replace '\\', '/')
        args = @("mcp")
        env = [PSCustomObject]@{
            HN_EDITION = "corporate"
            HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
            HN_UPDATE_URL = "https://releases.hypernexus.site/latest/version.json"
            TORMENTNEXUS_WORKSPACE_ROOT = ($env:USERPROFILE -replace '\\', '/')
        }
    }
    
    # Ensure mcpServers property exists
    if (-not $ExistingConfig.mcpServers) {
        $ExistingConfig | Add-Member -NotePropertyName "mcpServers" -NotePropertyValue ([PSCustomObject]@{}) -Force
    }
    
    # Add or update hypernexus server
    $ExistingConfig.mcpServers | Add-Member -NotePropertyName "hypernexus" -NotePropertyValue $McpServer -Force
    
    # Write config with proper formatting (2 space indent)
    $JsonOutput = $ExistingConfig | ConvertTo-Json -Depth 10
    # Clean up the JSON formatting
    $JsonOutput = $JsonOutput -replace '    ', '  '
    Set-Content -Path $ClaudeConfigFile -Value $JsonOutput -Encoding UTF8 -Force
    
    Write-Host "  ✓ Claude Desktop configured" -ForegroundColor Green
    Write-Host "    Config: $ClaudeConfigFile" -ForegroundColor Gray
} else {
    Write-Host "  ⚠ Claude Desktop not found at: $ClaudeConfigDir" -ForegroundColor Yellow
    Write-Host "    Install Claude Desktop from: https://claude.ai/download" -ForegroundColor Gray
}

# Configure Cursor MCP
$CursorConfigDir = "$env:APPDATA\Cursor\User"
$CursorConfigFile = "$CursorConfigDir\mcp.json"

if (Test-Path $CursorConfigDir) {
    Write-Host "  Found Cursor at: $CursorConfigDir" -ForegroundColor Gray
    
    # Backup existing config
    if (Test-Path $CursorConfigFile) {
        $BackupFile = "$CursorConfigFile.backup.$(Get-Date -Format 'yyyyMMdd-HHmmss')"
        Copy-Item -Path $CursorConfigFile -Destination $BackupFile -Force
    }
    
    $McpConfig = [PSCustomObject]@{
        mcpServers = [PSCustomObject]@{
            hypernexus = [PSCustomObject]@{
                command = ($ExePath -replace '\\', '/')
                args = @("mcp")
                env = [PSCustomObject]@{
                    HN_EDITION = "corporate"
                    HN_CLOUD_ENDPOINT = "https://cloud.hypernexus.site"
                    HN_UPDATE_URL = "https://releases.hypernexus.site/latest/version.json"
                    TORMENTNEXUS_WORKSPACE_ROOT = ($env:USERPROFILE -replace '\\', '/')
                }
            }
        }
    }
    $McpConfig | ConvertTo-Json -Depth 10 | Set-Content -Path $CursorConfigFile -Encoding UTF8 -Force
    Write-Host "  ✓ Cursor configured" -ForegroundColor Green
} else {
    Write-Host "  ⚠ Cursor not found" -ForegroundColor Yellow
}

# Configure VS Code MCP (if VS Code is installed)
$VSCodeSettingsDir = "$env:APPDATA\Code\User"
$VSCodeSettingsFile = "$VSCodeSettingsDir\settings.json"

if (Test-Path $VSCodeSettingsDir) {
    Write-Host "  Found VS Code at: $VSCodeSettingsDir" -ForegroundColor Gray
    
    if (Test-Path $VSCodeSettingsFile) {
        try {
            $VSCodeSettings = Get-Content -Path $VSCodeSettingsFile -Raw | ConvertFrom-Json
            if (-not $VSCodeSettings.'mcp.servers') {
                $VSCodeSettings | Add-Member -NotePropertyName "mcp.servers" -NotePropertyValue ([PSCustomObject]@{}) -Force
            }
            $VSCodeSettings.'mcp.servers' | Add-Member -NotePropertyName "hypernexus" -NotePropertyValue ([PSCustomObject]@{
                command = ($ExePath -replace '\\', '/')
                args = @("mcp")
            }) -Force
            $VSCodeSettings | ConvertTo-Json -Depth 10 | Set-Content -Path $VSCodeSettingsFile -Encoding UTF8 -Force
            Write-Host "  ✓ VS Code configured" -ForegroundColor Green
        } catch {
            Write-Host "  ⚠ Could not update VS Code settings" -ForegroundColor Yellow
        }
    }
}

Write-Host ""
Write-Host "═══════════════════════════════════════════" -ForegroundColor Green
Write-Host "  ✅ HyperNexus installed successfully!" -ForegroundColor Green
Write-Host "═══════════════════════════════════════════" -ForegroundColor Green
Write-Host ""
Write-Host "  📁 Install directory: $InstallDir" -ForegroundColor Cyan
Write-Host "  🏢 Corporate mode: ENABLED" -ForegroundColor Cyan
Write-Host "  ☁️  Cloud endpoint: cloud.hypernexus.site" -ForegroundColor Cyan
Write-Host "  🔄 Auto-update: ENABLED" -ForegroundColor Cyan
Write-Host ""
Write-Host "  Next steps:" -ForegroundColor Yellow
Write-Host "    1. Restart Claude Desktop to load the MCP server" -ForegroundColor White
Write-Host "    2. Open a new terminal (to refresh PATH)" -ForegroundColor White
Write-Host "    3. Run 'hypernexus serve' to start the local server" -ForegroundColor White
Write-Host "    4. Open http://localhost:7779/dashboard" -ForegroundColor White
Write-Host ""
Write-Host "  Pricing: `$50/seat/year (local + cloud)" -ForegroundColor Cyan
Write-Host "  https://cloud.hypernexus.site" -ForegroundColor Cyan
Write-Host ""
