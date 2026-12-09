# Muse Code: ensure meta model wiring (dual-model: spark default, wonder opt-in via META_MODEL).
# Token minted LIVE from pi auth.json (pi owns refresh) into this shell only (never stored; dies in ~24h).
node "$PSScriptRoot\install.mjs"
node "$PSScriptRoot\install.mjs" --check
# Dual-model: META_MODEL env override (default muse-spark-1.3-contributor, opt-in muse-wonder-1.0-contributor; meta/ prefix tolerated).
$MetaWanted = if ($env:META_MODEL) { $env:META_MODEL.Replace('meta/','') } else { 'muse-spark-1.3-contributor' }
$Model = if ($MetaWanted -in 'muse-spark-1.3-contributor', 'muse-wonder-1.0-contributor') { $MetaWanted } else { 'muse-spark-1.3-contributor' }
# Mint a live Meta key into this shell only (never stored; dies in ~24h):
$env:META_API_KEY = node "$PSScriptRoot\bin\meta-muse-key.mjs"
if ($env:META_API_KEY) { Write-Output "[hypernexus-muse-code] META_API_KEY live for this shell + model meta/$Model (pi owns refresh; /login meta in pi when it expires)." }
