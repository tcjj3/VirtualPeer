package main

import (
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"net/netip"
)

// A stack per peer ensures outbound TCP also uses the selected peer as source.
type switchboard struct {
	tun.Device
	byIP map[netip.Addr]tun.Device
}

func (s *switchboard) Write(bufs [][]byte, offset int) (int, error) {
	for i, b := range bufs {
		p := b[offset:]
		var dst netip.Addr
		if len(p) >= 40 && p[0]>>4 == 6 {
			dst = netip.AddrFrom16([16]byte(p[24:40]))
		} else if len(p) >= 20 && p[0]>>4 == 4 {
			dst = netip.AddrFrom4([4]byte(p[16:20]))
		} else {
			continue
		}
		if d := s.byIP[dst]; d != nil {
			if _, e := d.Write([][]byte{p}, 0); e != nil {
				return i, e
			}
		}
	}
	return len(bufs), nil
}
func attach(dev tun.Device, peers []netip.Addr) (map[netip.Addr]*netstack.Net, chan error, error) {
	sw := &switchboard{dev, map[netip.Addr]tun.Device{}}
	nets := map[netip.Addr]*netstack.Net{}
	errs := make(chan error, len(peers)+1)
	for _, p := range peers {
		d, n, e := netstack.CreateNetTUN([]netip.Addr{p}, nil, 1420)
		if e != nil {
			return nil, nil, e
		}
		sw.byIP[p] = d
		nets[p] = n
	}
	for _, d := range sw.byIP {
		go pump(d, dev, errs)
	}
	go pump(dev, sw, errs)
	return nets, errs, nil
}
