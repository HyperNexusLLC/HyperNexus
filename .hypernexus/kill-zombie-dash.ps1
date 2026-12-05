Get-CimInstance Win32_Process -Filter "Name='node.exe'" | ForEach-Object {
  if ($_.CommandLine -match 'server\.js|next-build|standalone') {
    Write-Output ("KILL " + $_.ProcessId + " :: " + $_.CommandLine.Substring(0, [Math]::Min(110, $_.CommandLine.Length)))
    Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
  }
}
