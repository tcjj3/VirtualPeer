package main

import (
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

func ports(m map[uint16]uint16) string {
	seen := map[uint16]bool{}
	var list []int
	for _, p := range m {
		if !seen[p] {
			list = append(list, int(p))
			seen[p] = true
		}
	}
	sort.Ints(list)
	var out []string
	for _, p := range list {
		out = append(out, strconv.Itoa(p))
	}
	return strings.Join(out, ",")
}

// Use one owned rule. Never delete by display name or touch user-created rules.
const preamble = `
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
$id='VirtualPeer.Managed.TCP.29bdfe36938b'
$tag='VirtualPeer auto-managed TCP v1'
function ClearVP {
 $old=Get-NetFirewallRule -PolicyStore PersistentStore -Name $id -ErrorAction SilentlyContinue
 if($old){
   if($old.Description -ne $tag){throw 'Rule name already in use by another program'}
   Remove-NetFirewallRule -PolicyStore PersistentStore -Name $id
 }
}
`

func installScript(host, peer netip.Addr, m map[uint16]uint16) string {
	return preamble + fmt.Sprintf(`
ClearVP
$profile=Get-NetConnectionProfile -InterfaceAlias 'VirtualPeer' -ErrorAction SilentlyContinue
if($profile){Write-Output ('VirtualPeer profile: '+$profile.NetworkCategory)}
New-NetFirewallRule -PolicyStore PersistentStore -Name $id -DisplayName 'VirtualPeer managed TCP' -Description $tag -Profile Any -Enabled True -Direction Inbound -Action Allow -Protocol TCP -InterfaceAlias 'VirtualPeer' -LocalAddress '%s' -RemoteAddress '%s' -LocalPort @('%s') | Out-Null
if(!(Get-NetFirewallRule -Name $id -PolicyStore ActiveStore -ErrorAction SilentlyContinue)){throw 'Rule missing from ActiveStore'}
`, host, peer, strings.ReplaceAll(ports(m), ",", "','"))
}
