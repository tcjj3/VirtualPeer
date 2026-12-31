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
		if e != nil || !a.Is4() || !a.IsPrivate() {
			return netip.Addr{}, fmt.Errorf("expected private IPv4 address, got %q", s)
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
			p.network = netip.PrefixFrom(a, 24).Masked()
		} else {
			p.network = netip.MustParsePrefix("10.253.0.0/30")
		}
	} else {
		n, e := netip.ParsePrefix(subnet)
		if e != nil || !n.Addr().Is4() || !n.Addr().IsPrivate() || n != n.Masked() || n.Bits() < 24 || n.Bits() > 30 {
			return p, fmt.Errorf("expected aligned private IPv4 subnet /24 to /30, got %q", subnet)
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
		if !p.network.Contains(a) || a == p.network.Addr() || !p.network.Contains(a.Next()) {
			return p, fmt.Errorf("%s is not a usable host in %s", a, p.network)
		}
	}
	return p, nil
}
