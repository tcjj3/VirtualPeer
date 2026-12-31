package main

import (
	"fmt"
	"net"
	"net/netip"
)

type addressPlan struct {
	network    netip.Prefix
	host, peer netip.Addr
}

func (p addressPlan) mask() string {
	return net.IP(net.CIDRMask(p.network.Bits(), 32)).String()
}

func planAddresses(subnet, host, peer string) (addressPlan, error) {
	var p addressPlan
	parse := func(s string) (netip.Addr, error) {
		if s == "" {
			return netip.Addr{}, nil
		}
		a, e := netip.ParseAddr(s)
		if e != nil || a.Zone() != "" || a.Is4In6() || !a.IsPrivate() {
			return netip.Addr{}, fmt.Errorf("expected private IPv4 or IPv6 ULA address, got %q", s)
		}
		return a, nil
	}
	var err error
	if p.host, err = parse(host); err != nil {
		return p, err
	}
	if p.peer, err = parse(peer); err != nil {
		return p, err
	}
	if subnet == "" {
		a := p.host
		if !a.IsValid() {
			a = p.peer
		}
		if a.IsValid() {
			bits := 24
			if a.Is6() {
				bits = 64
			}
			p.network = netip.PrefixFrom(a, bits).Masked()
		} else {
			p.network = netip.MustParsePrefix("10.253.0.0/30")
		}
	} else {
		n, e := netip.ParsePrefix(subnet)
		if e != nil || !n.Addr().IsPrivate() || n.Addr().Is4In6() || n != n.Masked() || (n.Addr().Is4() && (n.Bits() < 24 || n.Bits() > 30)) || (n.Addr().Is6() && (n.Bits() < 64 || n.Bits() > 126)) {
			return p, fmt.Errorf("expected aligned private IPv4 /24 to /30 or IPv6 ULA /64 to /126, got %q", subnet)
		}
		p.network = n
	}
	first := p.network.Addr().Next()
	second := first.Next()
	if !p.host.IsValid() {
		p.host = first
		if p.host == p.peer {
			p.host = second
		}
	}
	if !p.peer.IsValid() {
		p.peer = second
		if p.host == second {
			p.peer = first
		}
	}
	if p.host == p.peer {
		return p, fmt.Errorf("host and peer must be different")
	}
	for _, a := range []netip.Addr{p.host, p.peer} {
		if !p.network.Contains(a) || a == p.network.Addr() || (a.Is4() && !p.network.Contains(a.Next())) {
			return p, fmt.Errorf("%s is not a usable host in %s", a, p.network)
		}
	}
	return p, nil
}
