$conns = Get-NetTCPConnection -LocalPort 7778 -State Listen -ErrorAction SilentlyContinue
foreach ($c in $conns) {
  $proc = Get-CimInstance Win32_Process -Filter ("ProcessId=" + $c.OwningProcess)
  Write-Output ("PID: " + $proc.ProcessId)
  Write-Output ("CMD: " + $proc.CommandLine)
}
