package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net/http"
	"net/netip"
	"os"
	"testing"
	"time"
)

func TestPolicyFile(t *testing.T) {
	t.Setenv("VP_PASS", "test-secret")
	p := t.TempDir() + "/config.json"
	check := func(v string) error {
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.Bool("firewall", false, "")
		fs.Bool("trace", false, "")
		var pol policy
		if e := applyConfig(fs, p, &pol); e != nil {
			return e
		}
		if pol.Auth == nil || pol.Auth.Password != "test-secret" || len(pol.Upstreams) != 1 || pol.Upstreams[0].kind != "socks5" {
			t.Fatal("incorrect policy")
		}
		return nil
	}
	if err := check(`{"auth":{"username":"test","passwordEnv":"VP_PASS"},"upstreams":[{"url":"socks5://[fd66::1]:1080"}]}`); err != nil {
		t.Fatal(err)
	}
	if check(`{"auth":{"username":"test","passwordEnv":"VP_NO_SUCH_VALUE"}}`) == nil {
		t.Fatal("missing password accepted")
	}
}
func TestChain(t *testing.T) {
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	top, e := topologyFor("fd55::/64", "", "")
	check(e)
	dev, h, e := netstack.CreateNetTUN(top.hosts, nil, 1420)
	check(e)
	nets, _, e := attach(dev, top.peers)
	check(e)
	reverse, e := topologyFor("fd55::/64", top.peer.String(), top.host.String())
	check(e)
	auth := &credentials{Username: "demo", Password: "test-only"}
	a := gateway{policy{Auth: auth}, h, reverse, top.host}
	b := gateway{policy{Auth: auth}, nets[top.peer], top, top.peer}
	first := netip.AddrPortFrom(top.host, 18080)
	second := netip.AddrPortFrom(top.peer, 11080)
	dest := netip.AddrPortFrom(top.host, 18001)
	destListener, e := h.ListenTCPAddrPort(dest)
	check(e)
	defer destListener.Close()
	go func() {
		for {
			c, e := destListener.Accept()
			if e != nil {
				return
			}
			c.Write([]byte("ok"))
			c.Close()
		}
	}()
	for _, x := range []struct {
		g  gateway
		ep endpoint
	}{{a, endpoint{"http", first}}, {b, endpoint{"socks5", second}}, {a, endpoint{"socks5", netip.AddrPortFrom(top.host, 1080)}}} {
		l, e := x.g.start(x.ep)
		check(e)
		defer l.Close()
	}
	g := b
	g.policy = policy{Upstreams: []hop{{URL: "http://" + first.String(), Auth: auth}, {URL: "socks5://" + second.String(), Auth: auth}}}
	check(g.policy.validate())
	c, e := g.dial(context.Background(), "tcp", dest.String())
	check(e)
	c.SetDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 2)
	_, e = io.ReadFull(c, buf)
	check(e)
	c.Close()
	if string(buf) != "ok" {
		t.Fatal(buf)
	}
	for i := range g.policy.Upstreams {
		g.policy.Upstreams[i].Auth = &credentials{Username: "demo", Password: "wrong"}
		if c, e = g.dial(context.Background(), "tcp", dest.String()); e == nil {
			c.Close()
			t.Fatal("bad password permitted or direct fallback")
		}
		g.policy.Upstreams[i].Auth = auth
	}
	c, e = b.direct(context.Background(), "tcp", first.String())
	check(e)
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dest, dest)
	res, e := http.ReadResponse(bufio.NewReader(c), nil)
	check(e)
	c.Close()
	if res.StatusCode != 407 {
		t.Fatal(res.Status)
	}
	// One authenticated SOCKS upstream, with an actual UDP destination on the peer.
	g.policy = policy{Auth: auth, Upstreams: []hop{{URL: "socks5://[fd55::1]:1080", Auth: auth}}}
	check(g.policy.validate())
	ep := netip.AddrPortFrom(top.peer, 11081)
	l, e := g.start(endpoint{"socks5", ep})
	check(e)
	defer l.Close()
	udpDest := netip.AddrPortFrom(top.peer, 9001)
	server, e := g.ns.ListenUDPAddrPort(udpDest)
	check(e)
	defer server.Close()
	ctrl, e := h.DialTCPAddrPort(ep)
	check(e)
	defer ctrl.Close()
	ctrl.SetDeadline(time.Now().Add(4 * time.Second))
	req := hop{Auth: auth}
	ip, port, e := req.socksRequest(ctrl, 3, "[::]:0")
	check(e)
	u, e := h.DialUDPAddrPort(netip.AddrPort{}, netip.AddrPortFrom(netip.MustParseAddr(ip), port))
	check(e)
	defer u.Close()
	u.SetDeadline(time.Now().Add(3 * time.Second))
	server.SetDeadline(time.Now().Add(3 * time.Second))
	packet := append(frame(0, udpDest), 'A')
	packet[0] = 0
	_, e = u.Write(packet)
	check(e)
	r := make([]byte, 128)
	n, src, e := server.ReadFrom(r)
	check(e)
	if n != 1 || r[0] != 'A' {
		t.Fatal(n)
	}
	_, e = server.WriteTo([]byte("B"), src)
	check(e)
	n, e = u.Read(r)
	check(e)
	if n != 23 || r[22] != 'B' {
		t.Fatal(n)
	}
}

func TestShippedConfigs(t *testing.T) {
	t.Setenv("VP_PASSWORD", "example-test-only")
	for _, name := range []string{"ipv6", "authenticated", "upstream", "virtualpeer"} {
		fs := flag.NewFlagSet("vp", flag.ContinueOnError)
		var ps proxyList
		fs.Var(&ps, "proxy", "")
		for _, key := range []string{"host", "peer", "tcp", "udp", "subnet", "profile", "firewall", "trace"} {
			fs.String(key, "", "")
		}
		var pol policy
		if err := applyConfig(fs, name+".example.json", &pol); err != nil {
			t.Fatal(err)
		}
		get := func(s string) string { return fs.Lookup(s).Value.String() }
		top, e := topologyFor(get("subnet"), get("host"), get("peer"))
		if e != nil {
			t.Fatal(e)
		}
		_, eps, e := listeners(top, ps, get("tcp"), get("udp"))
		if e != nil || len(eps) < 2 {
			t.Fatal(name, eps, e)
		}
	}
}
