package main

import (
	"net/netip"
	"strings"
	"testing"
)

func TestScope(t *testing.T) {
	m, _ := rules("18010:8000,10810,18000:10810")
	s := installScript(netip.MustParseAddr("172.30.251.1"), netip.MustParseAddr("172.30.251.2"), m)
	for _, v := range []string{"-InterfaceAlias 'VirtualPeer'", "-LocalAddress '172.30.251.1'", "-RemoteAddress '172.30.251.2'", "-LocalPort @('8000','10810')", "-Direction Inbound", "-Protocol TCP"} {
		if !strings.Contains(s, v) {
			t.Fatal(v)
		}
	}
	if strings.Contains(s, "18000") || strings.Contains(s, "18010") {
		t.Fatal("front port leaked")
	}
}
