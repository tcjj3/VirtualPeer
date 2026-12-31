# VirtualPeer

[English](README.md) · 简体中文 · [繁體中文](README.zh-TW.md)

当其他设备能访问 Windows 电脑上的服务，而这台电脑自己连不上时，可以让客户端通过虚拟节点访问。运行时可离线，无需虚拟机、WSL 或第二台设备。

## 快速启动 · Windows x64

1. 从 [发布页](https://github.com/tcjj3/VirtualPeer/releases) 下载 Windows 压缩包，完整解压。未签名的 EXE 与 wintun.dll 放在同一目录。
2. 双击 check.cmd，确认 UAC，看到 `PASS round trip` 表示临时回显服务往返测试成功。
3. 执行第一条命令，等管理员窗口显示 Ready。启动监听 10.253.0.1:8000 的 HTTP 服务，在另一个窗口执行第二条命令。

```cmd
VirtualPeer.exe -tcp 18000:8000,10810 -firewall
curl.exe --noproxy "*" http://10.253.0.2:18000/
```

映射格式为「虚拟端口:实际端口」，单个数字表示同端口。已有 SOCKS5 服务可将客户端代理设成 10.253.0.2:10810。

## 原生代理与可选 JSON 配置

```cmd
VirtualPeer.exe -proxy socks5://1080 -proxy http://8080
VirtualPeer.exe -config virtualpeer.example.json
```

两条命令分别运行。第一条在首个 peer 启动两个代理。第二条读取[示例配置](virtualpeer.example.json)。双击 start-config.cmd 会在首次启动时复制为 virtualpeer.json，编辑副本后重启即可。命令行显式参数优先，传入 -proxy 会替换配置中的整个 proxies 列表。地址和映射使用逗号分隔的字符串，代理使用数组。只启动代理时不默认转发 TCP 8080。

每个监听端口指定一种协议。HTTP 支持普通请求与 HTTPS CONNECT 隧道，不解密 TLS。原生 SOCKS5 支持 CONNECT 和 UDP ASSOCIATE。客户端须保持 TCP 控制连接，向协商返回的虚拟 IP 和动态 UDP 端口发送数据，无需另加 -udp。使用 -tcp 转发第三方 SOCKS 服务时不会改写协商结果。

仅接受已配置的 host 地址，免认证，仅在可信电脑上使用。访问虚拟 host 走独立协议栈，需后端允许入站。其他单播 IPv4 目标走系统 DNS 和本机直连出口，不串联已有代理。不支持回环地址、虚拟 peer 目标、IPv6、SOCKS BIND 或 SOCKS 分片。-firewall 仅管理静态映射的后端端口。

## 多地址与 UDP

同一私有网段内的多个地址用英文逗号分隔。一个 host 可以服务多个 peer。两边数量相同则按顺序配对。其他组合使用 peerIP:端口=hostIP:端口 指定。每个 peer 使用独立协议栈，附加的 Windows 地址使用 SkipAsSource。

```cmd
VirtualPeer.exe -tcp 1080:10808 -udp 1080:10808 -firewall

VirtualPeer.exe -host "10.66.0.1,10.66.0.2" -peer "10.66.0.11,10.66.0.12" -tcp 1080:10808 -udp 5353:53 -firewall

VirtualPeer.exe -host 10.66.0.1 -peer "10.66.0.11,10.66.0.12" -tcp "10.66.0.11:1080=10.66.0.1:10808,10.66.0.12:1080=10.66.0.1:10809" -profile private
```

示例分别运行。单独使用 -udp 不启动 TCP 8080。每个 UDP 监听端口最多保留 512 个客户端会话，空闲 60 秒后释放。回包须来自指定的后端地址及端口。静态映射不会改写协议协商出的动态端口。自检在第一对地址上分别验证 TCP 和 UDP。

## 自定义 IPv4 地址

选一个空闲的私有网段。`-host` 是 Windows 虚拟网卡地址，后端服务绑定这里。客户端连接 `-peer`。指定任一或两个地址时，未写 -subnet 就自动推算 /24。宿主和对端默认分别取第一、第二个可用地址，遇到冲突自动交换未指定的一端。可用 -subnet 指定对齐的 /24 至 /30 网段，两端须在同一网段内。旧命令仍用原来的 /30。下例将 172.29.42.99:10810 转到 172.29.42.10:10810。

```cmd
VirtualPeer.exe -host 172.29.42.10 -peer 172.29.42.99 -tcp 8000,10810 -profile private
VirtualPeer.exe -peer 192.168.240.88 -test -firewall
```

## 原理与排错

客户端连接 Wintun 后方的 gVisor 虚拟节点 10.253.0.2。节点独立发起第二条 TCP 连接，回访宿主机 10.253.0.1。服务须能接受该地址上的连接，仅监听 127.0.0.1 无法使用。建议绑定虚拟接口地址，避免对公共网络开放。

* start.cmd 转发 8000、10810，使用 -firewall 仅允许虚拟对端通过该接口访问对应后端端口。
* start-private.cmd 使用 -profile private，沿用已有专用网络规则。默认 keep，可指定 public，退出时不回滚网络类别。
* -subnet 可换用未占用的私有 IPv4 /24–/30 网段。默认 10.253.0.0/30。-tcp 默认 8080。
* -test 临时自检，-trace 输出 TCP 控制头，-no-uac 在权限不足时直接报错。
* 在管理员窗口按 Ctrl+C 停止。异常退出后可用 VirtualPeer.exe -cleanup-firewall 清理程序创建的规则。
* 没有 A accepted 就查客户端代理和路由。B failed 查后端监听和入站规则。B connected 后再查应用协议。

## 构建

Linux 下准备 Go 1.24.5 或兼容版本、curl、zip、unzip 和 sha256sum。运行 `go test ./...` 和 `bash scripts/package.sh`。脚本校验 Wintun 压缩包并将成品写入 dist。可设置 WINTUN_ZIP 指向本地文件。驱动、UAC 和防火墙需在 Windows 实测。

[更新记录](CHANGELOG.md) · [安全说明](SECURITY.md) · [第三方许可](THIRD_PARTY_NOTICES.md)

[MIT License](LICENSE)
