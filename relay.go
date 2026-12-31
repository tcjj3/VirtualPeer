package main

import (
	"context"
	"fmt"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"log"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

func pump(a, b tun.Device, fail chan<- error) {
	buf := make([]byte, 65535)
	sizes := []int{0}
	for {
		n, e := a.Read([][]byte{buf}, sizes, 0)
		if e != nil {
			fail <- e
			return
		}
		if n == 0 {
			continue
		}
		p := buf[:sizes[0]]
		if len(p) < 20 || (p[0]>>4 != 4 && p[0]>>4 != 6) {
			continue
		}
		if trace {
			traceTCP(p)
		}
		if _, e = b.Write([][]byte{p}, 0); e != nil {
			fail <- e
			return
		}
	}
}
func link(a, b tun.Device) chan error {
	errs := make(chan error, 2)
	go pump(a, b, errs)
	go pump(b, a, errs)
	return errs
}
func rules(s string) (map[uint16]uint16, error) {
	m := map[uint16]uint16{}
	for _, r := range strings.Split(s, ",") {
		l, h, ok := strings.Cut(strings.TrimSpace(r), ":")
		if !ok {
			h = l
		}
		a, e := strconv.ParseUint(l, 10, 16)
		b, f := strconv.ParseUint(h, 10, 16)
		if e != nil || f != nil || a == 0 || b == 0 || m[uint16(a)] != 0 {
			return nil, fmt.Errorf("bad or duplicate port: %s", r)
		}
		m[uint16(a)] = uint16(b)
	}
	return m, nil
}
func serve(ns *netstack.Net, front, back netip.AddrPort, hosts ...netip.Addr) (net.Listener, error) {
	if len(hosts) == 0 {
		hosts = []netip.Addr{back.Addr()}
	}
	l, e := ns.ListenTCPAddrPort(front)
	if e != nil {
		return nil, e
	}
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			if !isLocal(c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap(), hosts) {
				c.Close()
				continue
			}
			go func(c net.Conn) {
				defer c.Close()
				log.Printf("A accepted %s -> %s", c.RemoteAddr(), front)
				ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
				d, e := ns.DialContextTCPAddrPort(ctx, back)
				cancel()
				if e != nil {
					log.Printf("B failed %s: %v (check listener and firewall; try -firewall -trace)", back, e)
					return
				}
				defer d.Close()
				log.Printf("B connected %s -> %s", d.LocalAddr(), back)
				done := make(chan struct{}, 2)
				copyHalf := func(dst, src net.Conn) {
					_, err := io.Copy(dst, src)
					if err != nil {
						dst.Close()
						src.Close()
					} else {
						dst.(interface{ CloseWrite() error }).CloseWrite()
					}
					done <- struct{}{}
				}
				go copyHalf(c, d)
				go copyHalf(d, c)
				<-done
				<-done
			}(c)
		}
	}()
	return l, nil
}
