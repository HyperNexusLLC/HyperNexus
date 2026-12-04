# use-meta-model.ps1 - mint a fresh Meta Model API key for the DeepSeek Harness GUI GUI harness.
# Dual-model: META_MODEL env override (default spark, opt-in wonder; meta/ prefix optional).
# MINTER PATTERN (per-invocation live mint - never snapshot a key).
# This script syncs the installed connection.json to the META_MODEL selection,
# then mints a FRESH key from pi's auth.json identity into this shell only.
# Minted keys die in ~24h; a pasted snapshot would rot. Never store the key.
#
#   $env:META_MODEL = 'muse-wonder-1.0-contributor'  # opt-in wonder (default spark)
#   .\addons\deepseek-harness-gui\use-meta-model.ps1                # mint + sync for DeepSeek Harness GUI
param()
$MetaWanted = if ($env:META_MODEL) { $env:META_MODEL.Replace('meta/','') } else { 'muse-spark-1.3-contributor' }
$Model = if ($MetaWanted -in 'muse-spark-1.3-contributor', 'muse-wonder-1.0-contributor') { $MetaWanted } else { 'muse-spark-1.3-contributor' }
$env:META_MODEL = $Model
& node (Join-Path $PSScriptRoot 'install.mjs')
if ($LASTEXITCODE -ne 0) { Write-Error 'install sync failed; connection.json not updated.'; exit 1 }
$mintScript = Join-Path $PSScriptRoot 'bin' 'meta-muse-key.mjs'
try {
  $fresh = & node $mintScript 2>$null
} catch {
  $fresh = $null
}
if ([string]::IsNullOrWhiteSpace($fresh)) {
  Write-Error 'Meta key mint failed. Run: node addons/deepseek-harness-gui/bin/meta-muse-key.mjs --check - if it reports an expired session, /login meta in pi first (pi owns the OAuth session).'
  exit 1
}
$env:META_MUSE_API_KEY = $fresh.Trim()
$env:OPENAI_API_KEY = $env:META_MUSE_API_KEY
$env:OPENAI_BASE_URL = 'http://127.0.0.1:7778/v1'
$env:OPENAI_MODEL = ('meta/' + $Model)
Write-Host '[hypernexus] minted fresh META_MUSE_API_KEY for this run only (value hidden, never stored). Model: meta/' + $Model + ' via kernel proxy.'
Write-Host 'Point the DeepSeek Harness GUI GUI at base URL http://127.0.0.1:7778/v1 with env ref META_MUSE_API_KEY; .deepseek-harness-gui/connection.json already pins meta/' + $Model + '.'
# Key dies with this shell env. Next run mints fresh again.
