package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type bufferedTunnel struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedTunnel) Read(b []byte) (int, error) { return c.r.Read(b) }
func (c *bufferedTunnel) CloseWrite() error {
	return c.Conn.(interface{ CloseWrite() error }).CloseWrite()
}

func checkAuthority(s string) error {
	h, p, e := net.SplitHostPort(s)
	n, pe := strconv.ParseUint(p, 10, 16)
	if e != nil || pe != nil || n == 0 || h == "" || len(h) > 255 {
		return fmt.Errorf("bad destination")
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		if ip.Zone() != "" || !ip.Unmap().IsGlobalUnicast() {
			return fmt.Errorf("invalid unicast target")
		}
	} else {
		for _, r := range h {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
				return fmt.Errorf("invalid host")
			}
		}
	}
	return nil
}

func (g gateway) chain(ctx context.Context, target string) (net.Conn, error) {
	if err := checkAuthority(target); err != nil {
		return nil, err
	}
	hs := g.policy.Upstreams
	c, e := g.direct(ctx, "tcp", hs[0].addr)
	if e != nil {
		return nil, e
	}
	if deadline, ok := ctx.Deadline(); ok {
		c.SetDeadline(deadline)
	}
	for i, h := range hs {
		next := target
		if i+1 < len(hs) {
			next = hs[i+1].addr
		}
		if e = checkAuthority(next); e == nil {
			if h.kind == "socks5" {
				_, _, e = h.socksRequest(c, 1, next)
			} else {
				c, e = h.connect(c, next)
			}
		}
		if e != nil {
			c.Close()
			return nil, fmt.Errorf("hop %d: %w", i+1, e)
		}
	}
	c.SetDeadline(time.Time{})
	return c, nil
}
func (h hop) connect(c net.Conn, target string) (net.Conn, error) {
	auth := ""
	if h.Auth != nil {
		auth = "Proxy-Authorization: " + h.Auth.basic() + "\r\n"
	}
	if _, e := fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n%s\r\n", target, target, auth); e != nil {
		return c, e
	}
	r := bufio.NewReader(c)
	res, e := http.ReadResponse(r, &http.Request{Method: "CONNECT"})
	if e != nil {
		return c, e
	}
	if res.StatusCode/100 != 2 {
		return c, fmt.Errorf("HTTP CONNECT status %d", res.StatusCode)
	}
	if r.Buffered() > 0 {
		return &bufferedTunnel{c, r}, nil
	}
	return c, nil
}
func (h hop) socksRequest(c net.Conn, cmd byte, target string) (string, uint16, error) {
	method := byte(0)
	if h.Auth != nil {
		method = 2
	}
	var reply [3]byte
	exchange := func(out []byte, n int) bool {
		if _, e := c.Write(out); e != nil {
			return false
		}
		_, e := io.ReadFull(c, reply[:n])
		return e == nil
	}
	if !exchange([]byte{5, 1, method}, 2) || reply[0] != 5 || reply[1] != method {
		return "", 0, fmt.Errorf("SOCKS negotiation failed")
	}
	if h.Auth != nil {
		u, p := h.Auth.Username, h.Auth.Password
		req := append([]byte{1, byte(len(u))}, u...)
		req = append(req, byte(len(p)))
		req = append(req, p...)
		if !exchange(req, 2) || reply[0] != 1 || reply[1] != 0 {
			return "", 0, fmt.Errorf("SOCKS authentication failed")
		}
	}
	host, port, e := net.SplitHostPort(target)
	if e != nil {
		return "", 0, e
	}
	n, e := strconv.ParseUint(port, 10, 16)
	if e != nil {
		return "", 0, e
	}
	req := []byte{5, cmd, 0}
	if ip, e := netip.ParseAddr(host); e == nil {
		ip = ip.Unmap()
		if ip.Is4() {
			req = append(req, 1)
		} else {
			req = append(req, 4)
		}
		req = append(req, ip.AsSlice()...)
	} else {
		if len(host) > 255 || strings.ContainsAny(host, "\r\n") {
			return "", 0, fmt.Errorf("invalid domain")
		}
		req = append(req, 3, byte(len(host)))
		req = append(req, host...)
	}
	if !exchange(binary.BigEndian.AppendUint16(req, uint16(n)), 3) || reply[0] != 5 || reply[1] != 0 || reply[2] != 0 {
		return "", 0, fmt.Errorf("SOCKS request rejected")
	}
	return readTarget(c)
}
