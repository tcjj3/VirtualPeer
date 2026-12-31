package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type proxyList []string

func (p *proxyList) String() string {
	if p == nil {
		return ""
	}
	return strings.Join(*p, ",")
}
func (p *proxyList) Set(v string) error { *p = append(*p, strings.Split(v, ",")...); return nil }

type configFile struct {
	policy
	Host     string   `json:"host"`
	Peer     string   `json:"peer"`
	Subnet   string   `json:"subnet"`
	TCP      string   `json:"tcp"`
	UDP      string   `json:"udp"`
	Profile  string   `json:"profile"`
	Firewall bool     `json:"firewall"`
	Trace    bool     `json:"trace"`
	Proxies  []string `json:"proxies"`
}

func applyConfig(fs *flag.FlagSet, file string, policies ...*policy) error {
	data, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	var c *configFile
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{239, 187, 191})))
	d.DisallowUnknownFields()
	if e = d.Decode(&c); e != nil {
		return fmt.Errorf("config: %w", e)
	}
	if c == nil || len(bytes.TrimSpace(bytes.TrimPrefix(data, []byte{239, 187, 191})[d.InputOffset():])) > 0 {
		return fmt.Errorf("expected one JSON object")
	}
	if err := c.policy.validate(); err != nil {
		return err
	}
	if len(policies) > 0 {
		*policies[0] = c.policy
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for k, v := range map[string]string{"host": c.Host, "peer": c.Peer, "subnet": c.Subnet, "tcp": c.TCP, "udp": c.UDP, "profile": c.Profile, "trace": strconv.FormatBool(c.Trace), "firewall": strconv.FormatBool(c.Firewall)} {
		if !set[k] && v != "" {
			if err := fs.Set(k, v); err != nil {
				return err
			}
		}
	}
	if !set["proxy"] {
		for _, p := range c.Proxies {
			if err := fs.Set("proxy", p); err != nil {
				return err
			}
		}
	}
	return nil
}

type endpoint struct {
	kind string
	addr netip.AddrPort
}

func listeners(t topology, spec proxyList, tcp, udp string) ([]mapping, []endpoint, error) {
	var m []mapping
	var e error
	if len(spec) == 0 || tcp != "" || udp != "" {
		m, e = mappings(t, tcp, udp)
		if e != nil {
			return nil, nil, e
		}
	}
	seen := map[netip.AddrPort]bool{}
	for _, r := range m {
		if r.proto == "TCP" {
			seen[r.front] = true
		}
	}
	var out []endpoint
	for _, v := range spec {
		kind, s, ok := strings.Cut(strings.TrimSpace(v), "://")
		if kind == "socks" {
			kind = "socks5"
		}
		if !ok || (kind != "socks5" && kind != "http") {
			return nil, nil, fmt.Errorf("expected socks5:// or http:// in %q", v)
		}
		if !strings.Contains(s, ":") {
			s = net.JoinHostPort(t.peer.String(), s)
		}
		a, err := netip.ParseAddrPort(s)
		if err != nil || a.Port() == 0 || !isLocal(a.Addr(), t.peers) || seen[a] {
			return nil, nil, fmt.Errorf("invalid, duplicate or unconfigured proxy endpoint %q", v)
		}
		seen[a] = true
		out = append(out, endpoint{kind, a})
	}
	return m, out, nil
}
