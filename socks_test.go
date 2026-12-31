package main

import (
	"context"
	"golang.org/x/net/proxy"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

type client struct{ ns *netstack.Net }

func (c client) Dial(network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return c.ns.DialContextTCPAddrPort(ctx, netip.MustParseAddrPort(addr))
}
func TestSocks(t *testing.T) {
	plan, err := planAddresses("", "172.29.42.10", "172.29.42.99")
	if err != nil {
		t.Fatal(err)
	}
	h, v := plan.host, plan.peer
	a, host, e := netstack.CreateNetTUN([]netip.Addr{h}, nil, 1420)
	if e != nil {
		t.Fatal(e)
	}
	b, peer, e := netstack.CreateNetTUN([]netip.Addr{v}, nil, 1420)
	if e != nil {
		t.Fatal(e)
	}
	link(a, b)
	f, d := netip.AddrPortFrom(v, 1080), netip.AddrPortFrom(h, 1080)
	l, e := host.ListenTCPAddrPort(d)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		c, e := l.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		check := func(s string) bool {
			buf := make([]byte, len(s))
			_, e := io.ReadFull(c, buf)
			return e == nil && string(buf) == s
		}
		if !check("\x05\x01\x00") {
			return
		}
		c.Write([]byte{5, 0})
		if !check("\x05\x01\x00\x03\x0bexample.org\x01\xbb") {
			return
		}
		c.Write([]byte{5, 0, 0, 1, 172, 29, 42, 10, 1, 2})
		if check("hello") {
			c.Write([]byte("world"))
		}
	}()
	r, e := serve(peer, f, d)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	p, e := proxy.SOCKS5("tcp", f.String(), nil, client{host})
	if e != nil {
		t.Fatal(e)
	}
	c, e := p.Dial("tcp", "example.org:443")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.Write([]byte("hello"))
	buf := make([]byte, 5)
	_, e = io.ReadFull(c, buf)
	if e != nil || string(buf) != "world" {
		t.Fatal(e, string(buf))
	}
}
