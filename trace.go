package main

import (
	"encoding/binary"
	"log"
	"net/netip"
)

var trace bool

func traceTCP(p []byte) {
	if len(p) < 40 {
		return
	}
	n := 40
	var src, dst netip.Addr
	if p[0]>>4 == 6 {
		if p[6] != 6 {
			return
		}
		src = netip.AddrFrom16([16]byte(p[8:24]))
		dst = netip.AddrFrom16([16]byte(p[24:40]))
	} else {
		if p[9] != 6 || binary.BigEndian.Uint16(p[6:8])&8191 != 0 {
			return
		}
		n = int(p[0]&15) * 4
		src = netip.AddrFrom4([4]byte(p[12:16]))
		dst = netip.AddrFrom4([4]byte(p[16:20]))
	}
	if n < 20 || n+20 > len(p) {
		return
	}
	t := p[n:]
	f := t[13]
	label := ""
	switch {
	case f&4 != 0:
		label = "RST"
	case f&18 == 18:
		label = "SYN-ACK"
	case f&2 != 0:
		label = "SYN"
	case f&1 != 0:
		label = "FIN"
	case f == 16 && int(t[12]>>4)*4 == len(t):
		label = "ACK"
	default:
		return
	}
	log.Printf("TCP %s:%d -> %s:%d %s seq=%d ack=%d", src, binary.BigEndian.Uint16(t), dst, binary.BigEndian.Uint16(t[2:]), label, binary.BigEndian.Uint32(t[4:]), binary.BigEndian.Uint32(t[8:]))
}
