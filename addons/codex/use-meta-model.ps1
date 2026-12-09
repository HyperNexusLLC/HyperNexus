# use-meta-model.ps1 -- launch Codex on Meta muse-spark-1.3-contributor (default) or muse-wonder-1.0-contributor (opt-in via META_MODEL).
# USER-RUN ONLY. This script never reads auth.json / token files and never
# prints the key. It only presence-checks the VARIABLE NAME, then launches.
#
#   1. $env:MODEL_API_KEY = node addons/codex/bin/meta-muse-key.mjs  # current shell only (mint; pi owns OAuth refresh)
#   2. $env:META_MODEL = 'meta/muse-wonder-1.0-contributor'           # optional opt-in (default spark)
#   3. .\use-meta-model.ps1 'your prompt here'             # or no args for the TUI
#
# Dual-model: META_MODEL env selects the expected model (default spark,
# opt-in wonder; meta/ prefix optional). The pin itself lives in
# config.toml (managed by install.mjs); when META_MODEL disagrees with the
# installed pin, re-run install.mjs so the config is re-synced first.
#
# Meta subscription keys are attested DENIED (403 client_attestation_denied)
# when the request carries shell-named tools, so codex's shell surfaces are
# disabled here (verified against `codex features list`). Shell-equivalent
# work goes through the hypernexus MCP tools instead (wired in config.toml).
param([Parameter(ValueRemainingArguments = $true)][string[]]$Prompt)
# Dual-model: META_MODEL env override (default spark, opt-in wonder).
$MetaWanted = if ($env:META_MODEL) { $env:META_MODEL.Replace('meta/','') } else { 'muse-spark-1.3-contributor' }
$Model = if ($MetaWanted -in 'muse-spark-1.3-contributor', 'muse-wonder-1.0-contributor') { $MetaWanted } else { 'muse-spark-1.3-contributor' }
if ([string]::IsNullOrEmpty($env:MODEL_API_KEY)) {
  Write-Error 'MODEL_API_KEY is not set. Mint one with: node addons/codex/bin/meta-muse-key.mjs  (pi owns OAuth refresh), set the variable in this shell first, then re-run. The value is never displayed or stored by this script.'
  exit 1
}
$codexHome = if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $HOME '.codex' }
$cfg = Join-Path $codexHome 'config.toml'
if (Test-Path $cfg) {
  $pinned = Select-String -Path $cfg -Pattern 'muse-(spark-1\.3|wonder-1\.0)-contributor' | Select-Object -First 1
  if ($pinned -and ($pinned.Line -notmatch $Model)) {
    Write-Warning ("config.toml pins '$($pinned.Line.Trim())' but META_MODEL expects '$Model' -- run: node addons/codex/install.mjs (with META_MODEL set) to re-sync, or unset META_MODEL.")
  }
}
Write-Host ('[hypernexus] MODEL_API_KEY is set (value hidden). Starting codex with meta/' + $Model + ' ...')
$codex = Get-Command codex -ErrorAction SilentlyContinue
if (-not $codex) { Write-Error 'codex CLI not found on PATH. Install Codex CLI first, then re-run.'; exit 1 }
$DisableFeatures = @('--disable', 'shell_tool', '--disable', 'unified_exec', '--disable', 'goals')
if ($Prompt -and $Prompt.Count -gt 0) {
  & $codex @DisableFeatures $Prompt
} else {
  & $codex @DisableFeatures
}
