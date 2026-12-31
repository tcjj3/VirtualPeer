package main

import (
	"flag"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"
)

var uacChild bool
var pauseAfter bool

func main() {
	uacChild = len(os.Args) > 1 && os.Args[1] == childMarker
	if uacChild {
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
	err := run()
	if err != nil {
		log.Print(err)
	}
	if uacChild && (err != nil || pauseAfter) {
		fmt.Print("Press Enter to close...")
		fmt.Scanln()
	}
	if err != nil {
		os.Exit(1)
	}
}
func run() error {
	spec := flag.String("tcp", "8080", "peer:host pairs, e.g. 18080:8080,11434")
	subnet := flag.String("subnet", "", "unused aligned private IPv4 /24 through /30 (default 10.253.0.0/30, inferred /24 with custom IPs)")
	hostIP := flag.String("host", "", "Windows virtual adapter IPv4")
	peerIP := flag.String("peer", "", "virtual peer IPv4 for clients")
	test := flag.Bool("test", false, "round trip test and exit")
	fw := flag.Bool("firewall", false, "manage scoped inbound TCP rule until exit")
	cleanup := flag.Bool("cleanup-firewall", false, "remove stale managed rule and exit")
	flag.BoolVar(&trace, "trace", false, "show SYN, SYN-ACK, RST, FIN and pure ACK headers")
	profile := flag.String("profile", "keep", "VirtualPeer network category: keep, private or public")
	noUAC := flag.Bool("no-uac", false, "fail if not already elevated instead of requesting UAC")
	flag.Parse()
	plan, planErr := planAddresses(*subnet, *hostIP, *peerIP)
	if !*cleanup && planErr != nil {
		return planErr
	}
	pauseAfter = *test || *cleanup
	if !windows.GetCurrentProcessToken().IsElevated() {
		if uacChild || *noUAC {
			return fmt.Errorf("administrator rights required")
		}
		return launchAdmin()
	}
	cat, err := profileName(*profile)
	if err != nil {
		return err
	}
	if *cleanup {
		if _, err := net.InterfaceByName("VirtualPeer"); err == nil {
			return fmt.Errorf("stop VirtualPeer before cleanup")
		}
		return clearRule()
	}
	m, e := rules(*spec)
	if e != nil {
		return e
	}
	h, v := plan.host, plan.peer
	addrs, e := net.InterfaceAddrs()
	if e != nil {
		return e
	}
	for _, a := range addrs {
		q, err := netip.ParsePrefix(a.String())
		if err == nil && q.Overlaps(plan.network) {
			return fmt.Errorf("%s overlaps local interface %s; choose another subnet", plan.network, q)
		}
	}
	const name = "VirtualPeer"
	if _, err := net.InterfaceByName(name); err == nil {
		return fmt.Errorf("VirtualPeer adapter already exists")
	}
	dev, e := tun.CreateTUN(name, 1420)
	if e != nil {
		return fmt.Errorf("run elevated with wintun.dll beside exe: %w", e)
	}
	defer dev.Close()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	nsdev, ns, e := netstack.CreateNetTUN([]netip.Addr{v}, nil, 1420)
	if e != nil {
		return e
	}
	errs := link(dev, nsdev)
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe"), "interface", "ipv4", "set", "address", "name="+name, "source=static", "address="+h.String(), "mask="+plan.mask(), "gateway=none", "store=active")
	if out, e := cmd.CombinedOutput(); e != nil {
		return fmt.Errorf("netsh: %s %w", out, e)
	}
	for i := 0; i < 50; i++ {
		a, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: h.AsSlice()})
		if err == nil {
			a.Close()
			break
		}
		if i == 49 {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	log.Println("Host", h, "Peer", v, "Network", plan.network)
	if cat != "" {
		if err := powershell(profileScript(cat, h)); err != nil {
			return fmt.Errorf("profile change failed: %w", err)
		}
	}
	if *test {
		l, e := net.Listen("tcp4", h.String()+":0")
		if e != nil {
			return e
		}
		defer l.Close()
		go func() {
			c, e := l.Accept()
			if e == nil {
				defer c.Close()
				io.Copy(c, c)
			}
		}()
		m = map[uint16]uint16{18081: uint16(l.Addr().(*net.TCPAddr).Port)}
	}
	if *fw {
		log.Printf("Firewall: VirtualPeer only, %s -> %s TCP %s", v, h, ports(m))
		defer func() {
			if err := clearRule(); err != nil {
				log.Print(err)
			}
		}()
		if err := powershell(installScript(h, v, m)); err != nil {
			return err
		}
	}
	for a, b := range m {
		front, back := netip.AddrPortFrom(v, a), netip.AddrPortFrom(h, b)
		l, e := serve(ns, front, back)
		if e != nil {
			return e
		}
		defer l.Close()
		log.Println(front, "->", back)
	}
	if *test {
		c, e := net.DialTimeout("tcp4", v.String()+":18081", 5*time.Second)
		if e != nil {
			return fmt.Errorf("A: %w", e)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(9 * time.Second))
		if _, e = c.Write([]byte("vp-ok")); e != nil {
			return e
		}
		b := make([]byte, 5)
		if _, e = io.ReadFull(c, b); e != nil {
			return fmt.Errorf("round trip: %w", e)
		}
		if string(b) != "vp-ok" {
			return fmt.Errorf("bad echo")
		}
		log.Println("PASS round trip")
		return nil
	}
	log.Println("Ready. Ctrl+C to stop.")
	select {
	case <-stop:
		return nil
	case err := <-errs:
		return err
	}
}
