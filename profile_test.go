package main

import (
	"net/netip"
	"strings"
	"testing"
)

func TestProfile(t *testing.T) {
	for k, v := range map[string]string{"keep": "", "PRIVATE": "Private", "public": "Public"} {
		r, e := profileName(k)
		if e != nil || r != v {
			t.Fatal(k)
		}
	}
	if _, e := profileName("Private;exit"); e == nil {
		t.Fatal("invalid profile")
	}
	s := profileScript("Private", netip.MustParseAddr("10.253.0.1"))
	for _, x := range []string{"-Name 'VirtualPeer'", "-InterfaceIndex $idx -NetworkCategory $target", "$ip='10.253.0.1'", "Verified VirtualPeer"} {
		if !strings.Contains(s, x) {
			t.Fatal(x)
		}
	}
}
