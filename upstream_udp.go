package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"
)

// Preserve SOCKS datagrams, with a distinct relay socket on each side.
// Only a single SOCKS5 hop can negotiate a UDP return path here.
func (g gateway) upstreamUDP(c net.Conn, client netip.Addr, port uint16) {
	fail := func(code byte) { c.Write(frame(code, netip.AddrPort{})) }
	hs := g.policy.Upstreams
	if len(hs) != 1 || hs[0].kind != "socks5" {
		fail(7)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctrl, e := g.direct(ctx, "tcp", hs[0].addr)
	if e != nil {
		fail(1)
		return
	}
	defer ctrl.Close()
	deadline, _ := ctx.Deadline()
	ctrl.SetDeadline(deadline)
	addr, p, e := hs[0].socksRequest(ctrl, 3, "0.0.0.0:0")
	if e != nil || p == 0 {
		fail(1)
		return
	}
	remote := ctrl.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
	relay, e := netip.ParseAddr(addr)
	if e != nil || (!relay.IsUnspecified() && relay.Unmap() != remote) {
		fail(2)
		return
	}
	out, e := g.direct(ctx, "udp", net.JoinHostPort(remote.String(), strconv.Itoa(int(p))))
	if e != nil {
		fail(1)
		return
	}
	defer out.Close()
	u, e := g.ns.ListenUDPAddrPort(netip.AddrPortFrom(g.ip, 0))
	if e != nil {
		fail(1)
		return
	}
	defer u.Close()
	if _, e = c.Write(frame(0, u.LocalAddr().(*net.UDPAddr).AddrPort())); e != nil {
		return
	}
	c.SetDeadline(time.Time{})
	ctrl.SetDeadline(time.Time{})
	done := make(chan struct{}, 4)
	stop := func() { done <- struct{}{} }
	for _, s := range []net.Conn{ctrl, c} {
		go func() { defer stop(); io.Copy(io.Discard, s) }()
	}
	go func() {
		defer stop()
		started := false
		buf := make([]byte, 65535)
		for {
			n, a, err := u.ReadFrom(buf)
			if err != nil {
				return
			}
			k := a.(*net.UDPAddr).AddrPort()
			if k.Addr().Unmap() != client || (port != 0 && k.Port() != port) || n < 4 || buf[0] != 0 || buf[1] != 0 || buf[2] != 0 {
				continue
			}
			if _, dst, err := readTarget(bytes.NewReader(buf[3:n])); err != nil || dst == 0 {
				continue
			}
			if !started {
				started = true
				port = k.Port()
				go func(to net.Addr) {
					defer stop()
					r := make([]byte, 65535)
					for {
						m, err := out.Read(r)
						if err != nil {
							return
						}
						if _, err = u.WriteTo(r[:m], to); err != nil {
							return
						}
					}
				}(a)
			}
			if _, err = out.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	<-done
}
