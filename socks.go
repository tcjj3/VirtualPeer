package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

func readTarget(r io.Reader) (string, uint16, error) {
	var one [1]byte
	if _, e := io.ReadFull(r, one[:]); e != nil {
		return "", 0, e
	}
	var host string
	switch one[0] {
	case 1:
		var ip [4]byte
		if _, e := io.ReadFull(r, ip[:]); e != nil {
			return "", 0, e
		}
		host = netip.AddrFrom4(ip).String()
	case 4:
		var ip [16]byte
		if _, e := io.ReadFull(r, ip[:]); e != nil {
			return "", 0, e
		}
		host = netip.AddrFrom16(ip).Unmap().String()
	case 3:
		if _, e := io.ReadFull(r, one[:]); e != nil || one[0] == 0 {
			return "", 0, fmt.Errorf("invalid domain length")
		}
		name := make([]byte, one[0])
		if _, e := io.ReadFull(r, name); e != nil {
			return "", 0, e
		}
		host = string(name)
	default:
		return "", 0, fmt.Errorf("unsupported address type")
	}
	var port uint16
	e := binary.Read(r, binary.BigEndian, &port)
	return host, port, e
}
func frame(code byte, a netip.AddrPort) []byte {
	b := []byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}
	if a.IsValid() {
		ip := a.Addr().Unmap()
		if ip.Is6() {
			b = make([]byte, 22)
			b[0] = 5
			b[1] = code
			b[3] = 4
		}
		copy(b[4:], ip.AsSlice())
		binary.BigEndian.PutUint16(b[len(b)-2:], a.Port())
	}
	return b
}
func (g gateway) socks(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(15 * time.Second))
	var h [3]byte
	if _, e := io.ReadFull(c, h[:2]); e != nil || h[0] != 5 {
		return
	}
	methods := make([]byte, h[1])
	if _, e := io.ReadFull(c, methods); e != nil {
		return
	}
	if !g.policy.Auth.accept(c, methods) {
		return
	}
	if _, e := io.ReadFull(c, h[:]); e != nil || h[0] != 5 || h[2] != 0 {
		return
	}
	fail := func(code byte) { c.Write(frame(code, netip.AddrPort{})) }
	host, port, e := readTarget(c)
	if e != nil {
		fail(8)
		return
	}
	switch h[1] {
	case 1:
		d, e := g.dial(context.Background(), "tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
		if e != nil {
			fail(5)
			return
		}
		defer d.Close()
		if _, e = c.Write(frame(0, d.LocalAddr().(*net.TCPAddr).AddrPort())); e != nil {
			return
		}
		c.SetDeadline(time.Time{})
		tunnel(c, d, c)
	case 3:
		client := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		if host != "::" && host != "0.0.0.0" && host != client.String() {
			fail(2)
			return
		}
		if len(g.policy.Upstreams) > 0 {
			g.upstreamUDP(c, client, port)
			return
		}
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
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); g.associate(ctx, u, client, port) }()
		io.Copy(io.Discard, c)
		cancel()
		u.Close()
		<-done
	default:
		fail(7)
	}
}

// One UDP listener per TCP control connection. Pin the client's UDP source
// port after its first well-formed datagram if not supplied in the request.
func (g gateway) associate(ctx context.Context, u net.PacketConn, client netip.Addr, port uint16) {
	flows := map[string]net.Conn{}
	var mu sync.Mutex
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, d := range flows {
			d.Close()
		}
	}()
	readBack := func(key string, d net.Conn, src net.Addr) {
		defer func() { mu.Lock(); delete(flows, key); mu.Unlock(); d.Close() }()
		header := frame(0, d.RemoteAddr().(*net.UDPAddr).AddrPort())
		header[0] = 0
		b := make([]byte, 65535)
		copy(b, header)
		for {
			n, e := d.Read(b[len(header):])
			if e != nil {
				return
			}
			d.SetReadDeadline(time.Now().Add(time.Minute))
			if n+len(header) <= 65507 {
				if _, e = u.WriteTo(b[:len(header)+n], src); e != nil {
					return
				}
			}
		}
	}
	b := make([]byte, 65535)
	for {
		n, src, e := u.ReadFrom(b)
		if e != nil {
			return
		}
		a := src.(*net.UDPAddr).AddrPort()
		if a.Addr().Unmap() != client || (port != 0 && port != a.Port()) || n < 4 || b[0] != 0 || b[1] != 0 || b[2] != 0 {
			continue
		}
		r := bytes.NewReader(b[3:n])
		host, p, e := readTarget(r)
		if e != nil || p == 0 {
			continue
		}
		port = a.Port()
		key := net.JoinHostPort(host, strconv.Itoa(int(p)))
		mu.Lock()
		d := flows[key]
		full := len(flows) >= 128
		mu.Unlock()
		if d == nil {
			if full {
				continue
			}
			d, e = g.dial(ctx, "udp", key)
			if e != nil {
				continue
			}
			mu.Lock()
			flows[key] = d
			mu.Unlock()
			d.SetReadDeadline(time.Now().Add(time.Minute))
			go readBack(key, d, src)
		}
		d.SetReadDeadline(time.Now().Add(time.Minute))
		d.Write(b[n-r.Len() : n])
	}
}
