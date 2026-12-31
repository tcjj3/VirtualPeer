package main

import (
	"golang.zx2c4.com/wireguard/tun/netstack"
	"log"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Each listener has a separate return path per client endpoint.
func serveUDP(ns *netstack.Net, front, back netip.AddrPort, hosts []netip.Addr, idle time.Duration) (net.PacketConn, error) {
	l, e := ns.ListenUDPAddrPort(front)
	if e != nil {
		return nil, e
	}
	go func() {
		var mu sync.Mutex
		sessions := map[netip.AddrPort]net.Conn{}
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			for _, c := range sessions {
				c.Close()
			}
		}()
		reply := func(key netip.AddrPort, c net.Conn) {
			defer func() {
				mu.Lock()
				if sessions[key] == c {
					delete(sessions, key)
				}
				mu.Unlock()
				c.Close()
			}()
			buf := make([]byte, 65535)
			for {
				n, e := c.Read(buf)
				if e != nil {
					return
				}
				c.SetReadDeadline(time.Now().Add(idle))
				if _, e = l.WriteTo(buf[:n], net.UDPAddrFromAddrPort(key)); e != nil {
					return
				}
			}
		}
		buf := make([]byte, 65535)
		for {
			n, a, e := l.ReadFrom(buf)
			if e != nil {
				return
			}
			k := a.(*net.UDPAddr).AddrPort()
			if !isLocal(k.Addr().Unmap(), hosts) {
				continue
			}
			mu.Lock()
			c := sessions[k]
			if c == nil {
				if len(sessions) >= 512 {
					mu.Unlock()
					continue
				}
				d, err := ns.DialUDPAddrPort(netip.AddrPortFrom(front.Addr(), 0), back)
				if err != nil {
					mu.Unlock()
					log.Print(err)
					continue
				}
				c = d
				sessions[k] = c
				c.SetReadDeadline(time.Now().Add(idle))
				go reply(k, c)
			}
			mu.Unlock()
			c.SetReadDeadline(time.Now().Add(idle))
			if _, err := c.Write(buf[:n]); err != nil {
				log.Printf("UDP %s: %v", back, err)
			}
		}
	}()
	return l, nil
}
