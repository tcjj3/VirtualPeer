package main

import (
	"fmt"
	"net/netip"
	"strings"
)

type topology struct {
	addressPlan
	hosts, peers []netip.Addr
}

func topologyFor(subnet, host, peer string) (topology, error) {
	var t topology
	hs, ps := strings.Split(host, ","), strings.Split(peer, ",")
	plan, e := planAddresses(subnet, strings.TrimSpace(hs[0]), strings.TrimSpace(ps[0]))
	if e != nil {
		return t, e
	}
	if (host == "" && len(ps) > 1) || (peer == "" && len(hs) > 1) {
		taken := map[string]bool{}
		for _, s := range append(hs, ps...) {
			taken[strings.TrimSpace(s)] = true
		}
		a := &plan.host
		if peer == "" {
			a = &plan.peer
		}
		if taken[a.String()] {
			candidate := plan.network.Addr().Next()
			for taken[candidate.String()] {
				candidate = candidate.Next()
			}
			*a = candidate
		}
	}
	t.addressPlan = plan
	seen := map[netip.Addr]bool{}
	for i, raw := range [][]string{hs, ps} {
		for j, s := range raw {
			var a netip.Addr
			if j == 0 && s == "" {
				if i == 0 {
					a = plan.host
				} else {
					a = plan.peer
				}
			} else {
				a, e = netip.ParseAddr(strings.TrimSpace(s))
				if e != nil {
					return t, e
				}
			}
			if seen[a] || !plan.network.Contains(a) || a == plan.network.Addr() || (a.Is4() && !plan.network.Contains(a.Next())) {
				return t, fmt.Errorf("duplicate or unusable IP %s in %s", a, plan.network)
			}
			seen[a] = true
			if i == 0 {
				t.hosts = append(t.hosts, a)
			} else {
				t.peers = append(t.peers, a)
			}
		}
	}
	return t, nil
}

type mapping struct {
	proto       string
	front, back netip.AddrPort
}

func mappings(t topology, tcp, udp string) ([]mapping, error) {
	if tcp == "" && udp == "" {
		tcp = "8080"
	}
	var out []mapping
	for _, proto := range []string{"TCP", "UDP"} {
		spec := tcp
		if proto == "UDP" {
			spec = udp
		}
		if spec == "" {
			continue
		}
		seen := map[netip.AddrPort]bool{}
		add := func(f, b netip.AddrPort) error {
			if seen[f] || f.Port() == 0 || b.Port() == 0 || !isLocal(f.Addr(), t.peers) || !isLocal(b.Addr(), t.hosts) {
				return fmt.Errorf("duplicate or unconfigured %s mapping %s=%s", proto, f, b)
			}
			seen[f] = true
			out = append(out, mapping{proto, f, b})
			return nil
		}
		for _, item := range strings.Split(spec, ",") {
			l, r, full := strings.Cut(strings.TrimSpace(item), "=")
			if full {
				f, e := netip.ParseAddrPort(l)
				if e != nil {
					return nil, e
				}
				b, e := netip.ParseAddrPort(r)
				if e != nil {
					return nil, e
				}
				if e = add(f, b); e != nil {
					return nil, e
				}
				continue
			}
			if len(t.hosts) != 1 && len(t.hosts) != len(t.peers) {
				return nil, fmt.Errorf("use peerIP:port=hostIP:port for unequal lists with multiple hosts")
			}
			m, e := rules(l)
			if e != nil {
				return nil, e
			}
			for i, p := range t.peers {
				h := t.host
				if len(t.hosts) > 1 {
					h = t.hosts[i]
				}
				for a, b := range m {
					if e = add(netip.AddrPortFrom(p, a), netip.AddrPortFrom(h, b)); e != nil {
						return nil, e
					}
				}
			}
		}
	}
	return out, nil
}
func isLocal(a netip.Addr, hosts []netip.Addr) bool {
	for _, h := range hosts {
		if a == h {
			return true
		}
	}
	return false
}
