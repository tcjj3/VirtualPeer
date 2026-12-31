package main

import (
	"context"
	"fmt"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"time"
)

type gateway struct {
	policy policy
	ns     *netstack.Net
	top    topology
	ip     netip.Addr
}

// Local virtual addresses use the peer stack. External targets use the OS
// with one DNS resolution and a numeric dial, never system proxy settings.
func (g gateway) dial(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if len(g.policy.Upstreams) > 0 {
		if network != "tcp" {
			return nil, fmt.Errorf("upstream requires UDP association")
		}
		return g.chain(ctx, address)
	}
	return g.direct(ctx, network, address)
}
func (g gateway) direct(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	var last error = fmt.Errorf("no usable IP target")
	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		a, e := netip.ParseAddrPort(net.JoinHostPort(ip.String(), port))
		if e != nil || a.Port() == 0 {
			continue
		}
		if isLocal(ip, g.top.hosts) {
			if network == "udp" {
				return g.ns.DialUDPAddrPort(netip.AddrPortFrom(g.ip, 0), a)
			}
			return g.ns.DialContextTCPAddrPort(ctx, a)
		}
		if g.top.network.Contains(ip) {
			continue
		}
		var d net.Dialer
		c, e := d.DialContext(ctx, network, a.String())
		if e == nil {
			return c, nil
		}
		last = e
	}
	return nil, last
}

type localListener struct {
	net.Listener
	hosts []netip.Addr
}

func (l localListener) Accept() (net.Conn, error) {
	for {
		c, e := l.Listener.Accept()
		if e != nil {
			return nil, e
		}
		if isLocal(c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap(), l.hosts) {
			return c, nil
		}
		c.Close()
	}
}
func (g gateway) start(ep endpoint) (net.Listener, error) {
	l, e := g.ns.ListenTCPAddrPort(ep.addr)
	if e != nil {
		return nil, e
	}
	only := localListener{l, g.top.hosts}
	if ep.kind == "http" {
		go g.httpServe(only)
	} else {
		go func() {
			for {
				c, e := only.Accept()
				if e != nil {
					return
				}
				go g.socks(c)
			}
		}()
	}
	return only, nil
}
func tunnel(a, b net.Conn, reader io.Reader) {
	done := make(chan struct{}, 2)
	pipe := func(dst net.Conn, src io.Reader) {
		_, e := io.Copy(dst, src)
		if e != nil {
			a.Close()
			b.Close()
		} else if w, ok := dst.(interface{ CloseWrite() error }); ok {
			w.CloseWrite()
		}
		done <- struct{}{}
	}
	go pipe(b, reader)
	go pipe(a, b)
	<-done
	<-done
}
