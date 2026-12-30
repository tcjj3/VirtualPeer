package main

import (
	"bytes"
	"context"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net/netip"
	"testing"
	"time"
)

func TestRelay(t *testing.T) {
	h, v := netip.MustParseAddr("10.253.0.1"), netip.MustParseAddr("10.253.0.2")
	a, host, e := netstack.CreateNetTUN([]netip.Addr{h}, nil, 1420)
	if e != nil {
		t.Fatal(e)
	}
	b, peer, e := netstack.CreateNetTUN([]netip.Addr{v}, nil, 1420)
	if e != nil {
		t.Fatal(e)
	}
	link(a, b)
	f, d := netip.AddrPortFrom(v, 18080), netip.AddrPortFrom(h, 8080)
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
		x, _ := io.ReadAll(c)
		c.Write(x)
	}()
	r, e := serve(peer, f, d)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, e := host.DialContextTCPAddrPort(ctx, f)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(8 * time.Second))
	x := bytes.Repeat([]byte("0123456789abcdef"), 65536)
	if _, e = c.Write(x); e != nil {
		t.Fatal(e)
	}
	c.CloseWrite()
	y, e := io.ReadAll(c)
	if e != nil || !bytes.Equal(x, y) {
		t.Fatalf("%v %d", e, len(y))
	}
}
func TestRules(t *testing.T) {
	m, e := rules("18080:8080,11434")
	if e != nil || m[18080] != 8080 || m[11434] != 11434 {
		t.Fatal(m, e)
	}
	for _, s := range []string{"0", "12:65536", "1,1", "abc"} {
		if _, e := rules(s); e == nil {
			t.Fatal(s)
		}
	}
}
