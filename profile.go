package main

import (
	"fmt"
	"net/netip"
	"strings"
)

func profileName(s string) (string, error) {
	switch strings.ToLower(s) {
	case "keep":
		return "", nil
	case "private":
		return "Private", nil
	case "public":
		return "Public", nil
	}
	return "", fmt.Errorf("use -profile keep, private or public")
}
func profileScript(category string, h netip.Addr) string {
	return fmt.Sprintf(`
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
$target='%s'
$ip='%s'
$a=Get-NetAdapter -Name 'VirtualPeer' -IncludeHidden
$idx=$a.InterfaceIndex
if(!$idx -or $a.Name -ne 'VirtualPeer'){throw 'VirtualPeer adapter missing'}
function ReadVP {
 $p=@(Get-NetConnectionProfile -InterfaceIndex $idx -ErrorAction SilentlyContinue)
 if($p.Count -eq 0){return}
 if($p.Count -ne 1 -or $p[0].InterfaceAlias -ne 'VirtualPeer'){throw 'Unexpected network profile'}
 if(!(Get-NetIPAddress -InterfaceIndex $idx -IPAddress $ip -AddressFamily IPv4 -ErrorAction SilentlyContinue)){throw 'VirtualPeer address changed'}
 return $p[0]
}
for($i=0;$i -lt 40;$i++){
 $p=ReadVP
 if($p){break}
 Start-Sleep -Milliseconds 250
}
if(!$p){throw 'VirtualPeer profile not ready'}
$old=[string]$p.NetworkCategory
Write-Output "VirtualPeer index=$idx profile=$old requested=$target"
if($old -notin @('Private','Public')){throw 'Refusing to modify managed profile'}
if($old -ne $target){
 Set-NetConnectionProfile -InterfaceIndex $idx -NetworkCategory $target -Confirm:$false
}
for($i=0;$i -lt 20;$i++){
 $p=ReadVP
 if($p -and ([string]$p.NetworkCategory -eq $target)){Write-Output "Verified VirtualPeer profile=$target"; exit 0}
 Start-Sleep -Milliseconds 250
}
throw 'Profile verification failed'
`, category, h)
}
