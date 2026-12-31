# Run only in a disposable Windows runner.
$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path .\VirtualPeer.exe).Path
function Get-VPRules {
  Get-NetFirewallRule -PolicyStore PersistentStore -Name 'VirtualPeer.Managed.29bdfe36938b.*' -ErrorAction SilentlyContinue
}
function Measure-VP {
  $rules = @(Get-VPRules).Count
  $nic = @(Get-NetAdapter -Name VirtualPeer -ErrorAction SilentlyContinue).Count
  $ips = @(Get-NetIPAddress -IPAddress '10.253.0.1' -ErrorAction SilentlyContinue).Count
  $routes = @(Get-NetRoute -DestinationPrefix '10.253.0.0/30' -ErrorAction SilentlyContinue).Count
  Write-Host "VP snapshot: adapters=$nic addresses=$ips routes=$routes rules=$rules"
  return ($rules + $nic + $ips + $routes)
}
function Start-VP([string]$options) {
  $proc = Start-Process $exe -ArgumentList "-no-uac -tcp 18080:8080 -udp 18081:8081 $options" -PassThru -RedirectStandardError vp-err.log -RedirectStandardOutput vp-out.log
  for ($i=0;$i -lt 90;$i++){
    if ($proc.HasExited) {break}
    if (Select-String -Quiet -Path vp-err.log -Pattern 'Ready\.') {return $proc}
    Start-Sleep -Seconds 1
  }
  Get-Content vp-err.log
  throw 'No ready signal'
}
if ((Measure-VP) -ne 0) {throw 'Unexpected runner state'}
$p = Start-VP '-firewall'
if (@(Get-VPRules).Count -ne 2) {throw 'Missing startup rules'}
$null = Measure-VP
Stop-Process -Id $p.Id -Force
$p.WaitForExit()
Start-Sleep -Seconds 8
$left = Measure-VP
Write-Host "Baseline after force stop: $left"
if ($left) { & $exe -cleanup-firewall -no-uac }
