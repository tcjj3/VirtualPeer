package main

import (
	"bytes"
	"context"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestMapping(t *testing.T) {
	top, e := topologyFor("", "10.55.0.1", "10.55.0.2,10.55.0.3")
	if e != nil {
		t.Fatal(e)
	}
	m, e := mappings(top, "1080:10808", "53:5353")
	if e != nil || len(m) != 4 {
		t.Fatal(m, e)
	}
	s := firewallFor(m)
	if strings.Count(s, "New-NetFirewallRule") != 4 || !strings.Contains(s, "-Protocol UDP") || strings.Contains(s, "'1080'") {
		t.Fatal(s)
	}
	m, e = mappings(top, "", "10.55.0.3:53=10.55.0.1:5353")
	if e != nil || len(m) != 1 || m[0].proto != "UDP" {
		t.Fatal(m, e)
	}
	for _, bad := range []string{"80,80", "10.55.0.2:80=10.55.0.9:80", "10.55.0.1:123=10.55.0.1:321", "abc:80"} {
		if _, e = mappings(top, bad, ""); e == nil {
			t.Fatal(bad)
		}
	}
}
func TestMulti(t *testing.T)  { multiTest(t, "10.55.0.1,10.55.0.11", "10.55.0.2,10.55.0.3") }
func TestMulti6(t *testing.T) { multiTest(t, "fd55::1,fd55::11", "fd55::2,fd55::3") }
func multiTest(t *testing.T, hosts, peers string) {
	top, e := topologyFor("", hosts, peers)
	if e != nil {
		t.Fatal(e)
	}
	dev, host, e := netstack.CreateNetTUN(top.hosts, nil, 1420)
	if e != nil {
		t.Fatal(e)
	}
	stacks, _, e := attach(dev, top.peers)
	if e != nil {
		t.Fatal(e)
	}
	routes, e := mappings(top, "1080:10808", "1080:10808")
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range routes {
		f, b := r.front, r.back
		if r.proto == "TCP" {
			backend, err := host.ListenTCPAddrPort(b)
			if err != nil {
				t.Fatal(err)
			}
			defer backend.Close()
			proxy, err := serve(stacks[f.Addr()], f, b, top.hosts...)
			if err != nil {
				t.Fatal(err)
			}
			defer proxy.Close()
			go func() {
				c, e := backend.Accept()
				if e == nil {
					defer c.Close()
					c.Write([]byte(c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().String()))
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			c, err := host.DialContextTCPAddrPort(ctx, f)
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(2 * time.Second))
			got, err := io.ReadAll(c)
			c.Close()
			if err != nil || string(got) != f.Addr().String() {
				t.Fatalf("%v %s %v", r, got, err)
			}
			continue
		}
		u, err := host.ListenUDPAddrPort(b)
		if err != nil {
			t.Fatal(err)
		}
		defer u.Close()
		l, err := serveUDP(stacks[f.Addr()], f, b, top.hosts, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		u.SetDeadline(time.Now().Add(4 * time.Second))
		var clients []net.Conn
		var senders []net.Addr
		buf := make([]byte, 8192)
		for i := 0; i < 2; i++ {
			c, err := host.DialUDPAddrPort(netip.AddrPort{}, f)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			clients = append(clients, c)
			c.SetDeadline(time.Now().Add(4 * time.Second))
			payload := bytes.Repeat([]byte{byte(i + 1)}, 4096)
			if _, err = c.Write(payload); err != nil {
				t.Fatal(err)
			}
			n, src, err := u.ReadFrom(buf)
			if err != nil || !bytes.Equal(buf[:n], payload) || src.(*net.UDPAddr).AddrPort().Addr() != f.Addr() {
				t.Fatalf("%v %v %d %v", r, src, n, err)
			}
			senders = append(senders, src)
		}
		if senders[0].String() == senders[1].String() {
			t.Fatal("collapsed UDP clients")
		}
		for i := 1; i >= 0; i-- {
			if _, err = u.WriteTo([]byte{byte(i)}, senders[i]); err != nil {
				t.Fatal(err)
			}
		}
		for i, c := range clients {
			n, err := c.Read(buf)
			if err != nil || n != 1 || buf[0] != byte(i) {
				t.Fatal(n, err)
			}
		}
	}
}
func TestOmittedHost(t *testing.T) {
	p, e := topologyFor("", "", "10.1.0.4,10.1.0.1")
	if e != nil || p.host.String() != "10.1.0.2" {
		t.Fatal(p, e)
	}
	if _, e = topologyFor("", "10.1.0.1", "10.1.0.4,10.1.0.1"); e == nil {
		t.Fatal("reused address")
	}
}
