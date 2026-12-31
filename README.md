# VirtualPeer

English · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md)

**Access a TCP or UDP service on your own Windows PC through a virtual peer.** If other machines can reach a service but local connections fail, VirtualPeer gives the client another path. It runs offline without a VM, WSL or a second device.

## Quick start · Windows x64

1. Extract the Windows ZIP from [Releases](https://github.com/tcjj3/VirtualPeer/releases). Keep `wintun.dll` beside the unsigned executable.
2. Run `check.cmd`, approve UAC and look for `PASS round trip`. Check that both TCP and UDP echo tests pass.
3. Run the first command below. Wait for `Ready` in the elevated window. Start your HTTP service on `10.253.0.1:8000` and run the second command in another terminal.

```cmd
VirtualPeer.exe -tcp 18000:8000,10810 -firewall
curl.exe --noproxy "*" http://10.253.0.2:18000/
```

The syntax is `peerPort:hostPort`. A single number maps a port to itself. For an existing SOCKS5 server on port 10810, configure the client to use `10.253.0.2:10810`. VirtualPeer forwards TCP, including SOCKS5 CONNECT.

## Native proxy listeners and optional JSON

```cmd
VirtualPeer.exe -proxy socks5://1080 -proxy http://8080
VirtualPeer.exe -config virtualpeer.example.json
```

Run one command at a time. The first starts two proxies on the first peer. The second reads the included [example](virtualpeer.example.json). Double-click start-config.cmd to create virtualpeer.json once and run it. Edit that copy and restart. Explicit CLI flags override JSON. Passing -proxy replaces the entire proxies list. Use comma-separated strings for addresses and port mappings and an array for proxies. A proxy-only configuration has no implicit TCP mapping.

Use socks5:// or http:// with a port or a configured peer IP and port. Each endpoint has one protocol. HTTP supports absolute HTTP requests and CONNECT tunnels without TLS interception. Native SOCKS5 supports CONNECT and UDP ASSOCIATE. The UDP client must use the returned peer address and dynamic port while keeping its TCP control connection open. No need for -udp. Static -tcp forwarding to a third-party SOCKS server does not rewrite its replies.

## Authentication, upstreams and IPv6

```cmd
VirtualPeer.exe -config authenticated.example.json
VirtualPeer.exe -config upstream.example.json
VirtualPeer.exe -config ipv6.example.json
VirtualPeer.exe -subnet fd66:42::/64 -test -firewall
```

Each command is independent. Use a trusted configuration. Authentication is optional and applies to all native listeners, not static port forwarding. The authenticated example requires VP_PASSWORD in the elevated process. It uses SOCKS5 username/password and HTTP Basic. Both are plaintext on the proxy link. A password field may replace passwordEnv in a protected local file. Only VP_ names are accepted. Never commit secrets.

The upstream example uses a SOCKS5 server on the Windows virtual host at 10.66.0.1:10808. Enable inbound access from the peer for that service. The firewall switch manages only static routes. The upstreams array is ordered from nearest to farthest. HTTP hops require CONNECT and SOCKS5 hops require CONNECT. Each hop can include its own auth object. Failed chains never fall back to a direct target connection. UDP supports direct mode or one SOCKS5 hop whose relay uses the control server IP or an unspecified address. HTTP and multi-hop chains reject UDP ASSOCIATE. No SOCKS BIND or SOCKS fragmentation.

Choose one virtual address family per run. IPv6 accepts a ULA /64 through /126 and defaults to /64 for custom IPv6 addresses. Use brackets around IPv6 endpoints with ports. External proxy targets can be IPv4 or IPv6 regardless of the virtual family. Clients must use a configured host address. The direct path excludes loopback and virtual peer addresses.

```json
{
  "proxies": ["socks5://1080", "http://8080"],
  "auth": {"username": "local", "passwordEnv": "VP_PASSWORD"},
  "upstreams": [
    {"url": "socks5://10.253.0.1:10808"},
    {"url": "http://proxy.example:3128", "auth": {"username": "user", "passwordEnv": "VP_HOP_PASSWORD"}}
  ]
}
```

## Multiple addresses and UDP

Use comma-separated IP addresses in the same private subnet. One host serves all peers. Equal-length lists pair in order. With other list sizes use explicit peerIP:port=hostIP:port rules. Quote lists in PowerShell. Each peer has its own network stack. Additional Windows addresses use SkipAsSource.

```cmd
VirtualPeer.exe -tcp 1080:10808 -udp 1080:10808 -firewall

VirtualPeer.exe -host "10.66.0.1,10.66.0.2" -peer "10.66.0.11,10.66.0.12" -tcp 1080:10808 -udp 5353:53 -firewall

VirtualPeer.exe -host 10.66.0.1 -peer "10.66.0.11,10.66.0.12" -tcp "10.66.0.11:1080=10.66.0.1:10808,10.66.0.12:1080=10.66.0.1:10809" -profile private
```

Run one example at a time. UDP-only launches do not start TCP 8080. Each UDP listener tracks up to 512 client endpoints for 60 seconds of inactivity. Replies must come from the mapped backend endpoint. Static forwarding does not rewrite dynamically negotiated ports. The self-test checks both protocols on the first pair.

## Custom IPv4 addresses

Choose an unused private subnet. `-host` is the Windows interface and backend address. Clients connect to `-peer`. Either option alone infers a /24, as does specifying both without a subnet. The host defaults to the first usable address and the peer to the second, swapping if needed. Use an aligned `-subnet` from /24 through /30 to choose the mask. Both addresses must be usable in that subnet. Without address flags the original /30 is unchanged. The example maps 172.29.42.99:10810 to 172.29.42.10:10810.

```cmd
VirtualPeer.exe -host 172.29.42.10 -peer 172.29.42.99 -tcp 8000,10810 -profile private
VirtualPeer.exe -peer 192.168.240.88 -test -firewall
```

## How it works

Windows connects to `10.253.0.2`, which belongs to the gVisor stack behind Wintun. That stack opens a second connection back to Windows at `10.253.0.1`. The backend sees the peer address. A listener bound only to `127.0.0.1` cannot accept this connection. Prefer binding to the virtual IP over exposing a wildcard listener on public networks.

| Option | Behavior |
|---|---|
| `-tcp` | Comma-separated mappings, default 8080 |
| `-subnet` | Private IPv4 /24–/30 or IPv6 ULA /64–/126, default 10.253.0.0/30 |
| `-firewall` | Allow only peer-to-host TCP or UDP on mapped backend ports through VirtualPeer |
| `-profile keep` | Default. Choose private or public to change the virtual network category. The change may persist |
| `-test` | TCP and UDP echo on the first pair instead of configured mappings |
| `-trace` | Print TCP control headers, including pure ACKs |
| `-no-uac` | Fail if elevation is required instead of prompting |

`start.cmd` forwards 8000 and 10810 with a scoped rule. `start-private.cmd` changes the virtual profile to Private and relies on existing rules. Stop with Ctrl+C in the elevated window. After a forced stop, run `VirtualPeer.exe -cleanup-firewall` to remove a stale managed rule.

**Troubleshooting.** No A accepted? Check client proxy settings and routing. B failed? Check the listener address, port, firewall profile and explicit blocks. B connected? Test the application protocol. A successful client TCP handshake alone only proves the first leg.

## Unexpected exits

When VirtualPeer installs firewall rules, a second VirtualPeer.exe waits on a pipe. Closing the app or killing only the main process signals the helper to remove managed rules and exit. It does not install a service, startup entry or task. If both processes stop or power fails, stale rules may remain until the next elevated launch, even one without -firewall. To clean them manually with the app stopped, run `VirtualPeer.exe -cleanup-firewall`. A single-instance lock prevents overlap during cleanup.

This does not uninstall the shared Wintun driver, delete Windows network history, reverse explicit profile choices or change manual rules. A hard shutdown cannot be cleaned while the machine is off.

## Build and test

Use Linux or a Bash environment with Go 1.24.5 or compatible, curl, zip, unzip and sha256sum. Run `go test ./...`, then `bash scripts/package.sh`. The script verifies the pinned Wintun archive and writes the x64 ZIP and checksum under dist. Set WINTUN_ZIP to reuse a local archive. Tests use paired userspace stacks. Check UAC, firewall and driver behavior on Windows.

[Changes](CHANGELOG.md) · [Security](SECURITY.md) · [Third-party terms](THIRD_PARTY_NOTICES.md)

[MIT License](LICENSE)
