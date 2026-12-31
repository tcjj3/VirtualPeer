## 1.4.0 · Custom IPv4 addresses

Download **VirtualPeer-1.4.0-win64.zip** for Windows x64.

* Set either or both of `-host` and `-peer`. Custom addresses infer a private /24 unless you specify an aligned /24 through /30.
* Existing commands retain the default 10.253.0.0/30. Check for overlapping local interface networks before creating the adapter.
* Use the selected addresses for the interface, relay, profile checks, firewall scope and echo test.

## 1.3.0 · Initial public release

For Windows x64, download the matching Windows ZIP, extract it, then run `check.cmd` and approve UAC. The GitHub source archives do not contain the executable or driver.

* Request elevation automatically and preserve CLI arguments. Use `-no-uac` for scripts.
* Forward named IPv4 TCP ports through an offline Wintun peer backed by gVisor.
* Choose between an interface-scoped firewall rule and an optional network profile change.
* Trace TCP control headers or test a full round trip without Internet access.

Limitations include TCP only, no loopback-only backends, and separate TCP connections on each side. The executable is unsigned.

### Development milestones

* 1.2.0 — Optional network category selection and verification.
* 1.1.0 — Scoped firewall rule lifecycle and packet tracing.
* 1.0.0 — Virtual peer, port mappings and echo self-test.
