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

const preamble = `
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
function ClearVP {
 $old=Get-NetFirewallRule -PolicyStore PersistentStore -Name 'VirtualPeer.Managed.TCP.29bdfe36938b','VirtualPeer.Managed.29bdfe36938b.*' -ErrorAction SilentlyContinue
 foreach($item in $old){
  if(($item.Name -eq 'VirtualPeer.Managed.TCP.29bdfe36938b' -and $item.Description -eq 'VirtualPeer auto-managed TCP v1') -or ($item.Name -like 'VirtualPeer.Managed.29bdfe36938b.*' -and $item.Description -eq 'VirtualPeer managed v1.5')){
    $item | Remove-NetFirewallRule
  }
 }
}
`

func firewallFor(routes []mapping) string {
	type key struct {
		protocol   string
		host, peer netip.Addr
	}
	groups := map[key]map[uint16]uint16{}
	var keys []key
	for _, r := range routes {
		k := key{r.proto, r.back.Addr(), r.front.Addr()}
		if groups[k] == nil {
			groups[k] = map[uint16]uint16{}
			keys = append(keys, k)
		}
		groups[k][r.front.Port()] = r.back.Port()
	}
	var b strings.Builder
	b.WriteString(preamble + "\nClearVP\n")
	b.WriteString(`$profile=Get-NetConnectionProfile -InterfaceAlias 'VirtualPeer' -ErrorAction SilentlyContinue
if($profile){Write-Output ('VirtualPeer profile: '+$profile.NetworkCategory)}
`)
	for i, k := range keys {
		fmt.Fprintf(&b, `
$id='VirtualPeer.Managed.29bdfe36938b.%d'
New-NetFirewallRule -PolicyStore PersistentStore -Name $id -DisplayName $id -Description 'VirtualPeer managed v1.5' -Profile Any -Enabled True -Direction Inbound -Action Allow -Protocol %s -InterfaceAlias 'VirtualPeer' -LocalAddress '%s' -RemoteAddress '%s' -LocalPort @('%s') | Out-Null
if(!(Get-NetFirewallRule -Name $id -PolicyStore ActiveStore -ErrorAction SilentlyContinue)){throw 'Rule missing from ActiveStore'}
`, i, k.protocol, k.host, k.peer, strings.ReplaceAll(ports(groups[k]), ",", "','"))
	}
	return b.String()
}
