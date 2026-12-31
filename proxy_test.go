package main

import (
	"bufio"
	"bytes"
	"flag"
	"golang.org/x/net/proxy"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	fs := flag.NewFlagSet("vp", flag.ContinueOnError)
	var ps proxyList
	fs.Var(&ps, "proxy", "")
	for _, k := range []string{"subnet", "host", "peer", "tcp", "udp", "profile", "firewall", "trace"} {
		fs.String(k, "", "")
	}
	fs.Parse([]string{"-tcp", "9000"})
	if err := applyConfig(fs, "virtualpeer.example.json"); err != nil {
		t.Fatal(err)
	}
	val := func(k string) string { return fs.Lookup(k).Value.String() }
	top, err := topologyFor(val("subnet"), val("host"), val("peer"))
	if err != nil {
		t.Fatal(err)
	}
	m, p, err := listeners(top, ps, val("tcp"), val("udp"))
	if err != nil || len(m) != 4 || len(p) != 4 || m[0].front.Port() != 9000 {
		t.Fatal(m, p, err)
	}
	if _, _, e := listeners(top, ps, "1080", ""); e == nil {
		t.Fatal("conflict")
	}
	m, p, err = listeners(top, proxyList{"socks://1080", "http://8080"}, "", "")
	if err != nil || len(m) != 0 || len(p) != 2 {
		t.Fatal(m, p, err)
	}
}
func TestGateways(t *testing.T)  { testGateways(t, "") }
func TestGateways6(t *testing.T) { testGateways(t, "fd66:beef::/64") }
func testGateways(t *testing.T, subnet string) {
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	top, e := topologyFor(subnet, "", "")
	check(e)
	dev, h, e := netstack.CreateNetTUN(top.hosts, nil, 1420)
	check(e)
	ns, _, e := attach(dev, top.peers)
	check(e)
	g := gateway{policy{}, ns[top.peer], top, top.peer}
	target := netip.AddrPortFrom(top.host, 8123)
	l, e := h.ListenTCPAddrPort(target)
	check(e)
	defer l.Close()
	srv := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, "test-ok")
	})}
	go srv.Serve(l)
	defer srv.Close()
	sp := netip.AddrPortFrom(top.peer, 1080)
	hp := netip.AddrPortFrom(top.peer, 8080)
	for _, p := range []endpoint{{"socks5", sp}, {"http", hp}} {
		a, e := g.start(p)
		check(e)
		defer a.Close()
	}
	dial := client{h}
	request := "GET / HTTP/1.1\r\nHost: " + target.String() + "\r\nConnection: close\r\n\r\n"
	for _, mode := range []string{"socks", "http", "connect"} {
		var c net.Conn
		var br *bufio.Reader
		if mode == "socks" {
			d, e := proxy.SOCKS5("tcp", sp.String(), nil, dial)
			check(e)
			c, e = d.Dial("tcp", target.String())
			check(e)
		} else {
			c, e = dial.Dial("tcp", hp.String())
			check(e)
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		br = bufio.NewReader(c)
		switch mode {
		case "http":
			_, e = io.WriteString(c, "GET http://"+target.String()+"/ HTTP/1.1\r\nHost: "+target.String()+"\r\nProxy-Authorization: secret\r\nConnection: close\r\n\r\n")
		case "connect":
			_, e = io.WriteString(c, "CONNECT "+target.String()+" HTTP/1.1\r\nHost: "+target.String()+"\r\n\r\n"+request)
			check(e)
			res, e := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
			check(e)
			if res.StatusCode != 200 {
				t.Fatal(res.Status)
			}
		default:
			_, e = io.WriteString(c, request)
		}
		check(e)
		resp, e := http.ReadResponse(br, nil)
		check(e)
		data, e := io.ReadAll(resp.Body)
		check(e)
		resp.Body.Close()
		c.Close()
		if string(data) != "test-ok" {
			t.Fatalf("%s: %s %s", mode, resp.Status, data)
		}
		t.Log(mode, "OK")
	}
	backend, e := h.ListenUDPAddrPort(target)
	check(e)
	defer backend.Close()
	c, e := dial.Dial("tcp", sp.String())
	check(e)
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	_, e = c.Write([]byte{5, 1, 0, 5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	check(e)
	var response [5]byte
	_, e = io.ReadFull(c, response[:])
	check(e)
	if !bytes.Equal(response[:], []byte{5, 0, 5, 0, 0}) {
		t.Fatal(response)
	}
	addr, port, err := readTarget(c)
	check(err)
	relay := netip.AddrPortFrom(netip.MustParseAddr(addr), port)
	if relay.Addr() != top.peer || relay.Port() == 0 {
		t.Fatal(relay)
	}
	u, e := h.DialUDPAddrPort(netip.AddrPort{}, relay)
	check(e)
	defer u.Close()
	u.SetDeadline(time.Now().Add(4 * time.Second))
	backend.SetDeadline(time.Now().Add(4 * time.Second))
	pkt := append(frame(0, target), []byte("hello")...)
	pkt[0] = 0
	_, e = u.Write(pkt)
	check(e)
	b := make([]byte, 1024)
	n, a, e := backend.ReadFrom(b)
	check(e)
	if string(b[:n]) != "hello" {
		t.Fatal(n)
	}
	_, e = backend.WriteTo(b[:n], a)
	check(e)
	n, e = u.Read(b)
	check(e)
	if !bytes.Equal(pkt, b[:n]) {
		t.Fatal(b[:n])
	}
	check(c.Close())
	until := time.Now().Add(2 * time.Second)
	for {
		probe, err := g.ns.ListenUDPAddrPort(relay)
		if err == nil {
			probe.Close()
			break
		}
		if time.Now().After(until) {
			t.Fatal("UDP listener leaked", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Log("UDP ASSOCIATE and release OK", relay)
}
