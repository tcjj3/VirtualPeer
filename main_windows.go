package main

import (
	"flag"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"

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
	if len(os.Args) == 2 && os.Args[1] == guardArg {
		os.Exit(guardMain())
	}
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
func run() (result error) {
	udp := flag.String("udp", "", "UDP peer:host or peerIP:port=hostIP:port mappings")
	spec := flag.String("tcp", "", "peer:host pairs, e.g. 18080:8080,11434")
	subnet := flag.String("subnet", "", "private IPv4 /24-/30 or IPv6 ULA /64-/126")
	hostIP := flag.String("host", "", "Windows virtual adapter IP list")
	peerIP := flag.String("peer", "", "virtual peer IP list")
	test := flag.Bool("test", false, "round trip test and exit")
	fw := flag.Bool("firewall", false, "manage scoped inbound rules until exit")
	cleanup := flag.Bool("cleanup-firewall", false, "remove stale managed rule and exit")
	flag.BoolVar(&trace, "trace", false, "show SYN, SYN-ACK, RST, FIN and pure ACK headers")
	profile := flag.String("profile", "keep", "VirtualPeer network category: keep, private or public")
	noUAC := flag.Bool("no-uac", false, "fail if not already elevated instead of requesting UAC")
	var pol policy
	var proxies proxyList
	flag.Var(&proxies, "proxy", "repeat socks5://[peerIP:]port or http://[peerIP:]port")
	config := flag.String("config", "", "optional JSON file")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}
	if *config != "" && !*cleanup {
		path, e := filepath.Abs(*config)
		if e != nil {
			return e
		}
		*config = path
		if err := applyConfig(flag.CommandLine, path, &pol); err != nil {
			return err
		}
	}
	plan, planErr := topologyFor(*subnet, *hostIP, *peerIP)
	if !*cleanup && planErr != nil {
		return planErr
	}
	pauseAfter = *test || *cleanup
	if !windows.GetCurrentProcessToken().IsElevated() {
		if uacChild || *noUAC {
			return fmt.Errorf("administrator rights required")
		}
		return launchAdmin(*config)
	}
	lock, err := instanceLock()
	if err != nil {
		return err
	}
	defer windows.CloseHandle(lock)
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
	if _, err := net.InterfaceByName("VirtualPeer"); err == nil {
		return fmt.Errorf("VirtualPeer adapter already exists")
	}
	if hasManagedRules() {
		log.Print("Recovering previous firewall rules")
		if err := clearRule(); err != nil {
			return err
		}
	}
	var routes []mapping
	var endpoints []endpoint
	if !*test {
		var err error
		routes, endpoints, err = listeners(plan, proxies, *spec, *udp)
		if err != nil {
			return err
		}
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
	nets, errs, e := attach(dev, plan.peers)
	if e != nil {
		return e
	}

	tcpFamily, udpFamily := "tcp4", "udp4"
	if h.Is6() {
		tcpFamily, udpFamily = "tcp6", "udp6"
		script := "$ErrorActionPreference='Stop'\n"
		for i, ip := range plan.hosts {
			script += fmt.Sprintf("New-NetIPAddress -InterfaceAlias 'VirtualPeer' -AddressFamily IPv6 -IPAddress '%s' -PrefixLength %d -SkipAsSource $%t -PolicyStore ActiveStore | Out-Null\n", ip, plan.network.Bits(), i > 0)
		}
		if err := powershell(script); err != nil {
			return err
		}
	} else {
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe"), "interface", "ipv4", "set", "address", "name="+name, "source=static", "address="+h.String(), "mask="+plan.mask(), "gateway=none", "store=active")
		if out, e := cmd.CombinedOutput(); e != nil {
			return fmt.Errorf("netsh: %s %w", out, e)
		}
		for _, alias := range plan.hosts[1:] {
			extra := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe"), "interface", "ipv4", "add", "address", "name="+name, "address="+alias.String(), "mask="+plan.mask(), "skipassource=true", "store=active")
			if out, err := extra.CombinedOutput(); err != nil {
				return fmt.Errorf("add %s: %s %w", alias, out, err)
			}
		}
	}
	for _, ip := range plan.hosts {
		for i := 0; i < 50; i++ {
			a, err := net.ListenTCP(tcpFamily, &net.TCPAddr{IP: ip.AsSlice()})
			if err == nil {
				a.Close()
				break
			}
			if i == 49 {
				return err
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	log.Println("Host", plan.hosts, "Peer", plan.peers, "Network", plan.network)
	if cat != "" {
		if err := powershell(profileScript(cat, h)); err != nil {
			return fmt.Errorf("profile change failed: %w", err)
		}
	}
	if *test {
		l, e := net.Listen(tcpFamily, net.JoinHostPort(h.String(), "0"))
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
		u, err := net.ListenUDP(udpFamily, net.UDPAddrFromAddrPort(netip.AddrPortFrom(h, 0)))
		if err != nil {
			return err
		}
		defer u.Close()
		go func() {
			buf := make([]byte, 64)
			n, a, e := u.ReadFromUDP(buf)
			if e == nil {
				u.WriteToUDP(buf[:n], a)
			}
		}()
		f := netip.AddrPortFrom(v, 18081)
		routes = []mapping{{"TCP", f, l.Addr().(*net.TCPAddr).AddrPort()}, {"UDP", f, u.LocalAddr().(*net.UDPAddr).AddrPort()}}
	}
	if *fw && len(routes) > 0 {
		log.Print("Firewall: scoped to VirtualPeer endpoints")
		guard, err := startGuard(lock)
		if err != nil {
			return err
		}
		defer func() {
			if err := guard.finish(); err != nil {
				log.Print(err)
				if result == nil {
					result = err
				}
			}
		}()
		if err := runPS(firewallFor(routes), guard.pipe); err != nil {
			return err
		}
	}
	for _, r := range routes {
		ns := nets[r.front.Addr()]
		var listener io.Closer
		if r.proto == "TCP" {
			listener, e = serve(ns, r.front, r.back, plan.hosts...)
		} else {
			listener, e = serveUDP(ns, r.front, r.back, plan.hosts, 60*time.Second)
		}
		if e != nil {
			return fmt.Errorf("%s %s: %w", r.proto, r.front, e)
		}
		defer listener.Close()
		log.Println(r.proto, r.front, "->", r.back)
	}
	if *test {
		c, e := net.DialTimeout(tcpFamily, net.JoinHostPort(v.String(), "18081"), 5*time.Second)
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
		log.Println("PASS round trip TCP")
		uc, err := net.Dial(udpFamily, net.JoinHostPort(v.String(), "18081"))
		if err != nil {
			return err
		}
		defer uc.Close()
		uc.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err = uc.Write([]byte("vp-udp")); err != nil {
			return err
		}
		msg := make([]byte, 64)
		n, err := uc.Read(msg)
		if err != nil {
			return fmt.Errorf("UDP echo: %w", err)
		}
		if string(msg[:n]) != "vp-udp" {
			return fmt.Errorf("bad UDP echo")
		}
		log.Println("PASS round trip UDP")
		return nil
	}
	for _, ep := range endpoints {
		g := gateway{pol, nets[ep.addr.Addr()], plan, ep.addr.Addr()}
		l, err := g.start(ep)
		if err != nil {
			return err
		}
		defer l.Close()
		log.Printf("Proxy %s://%s (host clients only)", ep.kind, ep.addr)
	}
	log.Println("Ready. Ctrl+C to stop.")
	select {
	case <-stop:
		return nil
	case err := <-errs:
		return err
	}
}
