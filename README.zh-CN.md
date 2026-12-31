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

## 认证、上游与 IPv6

```cmd
VirtualPeer.exe -config authenticated.example.json
VirtualPeer.exe -config upstream.example.json
VirtualPeer.exe -config ipv6.example.json
VirtualPeer.exe -subnet fd66:42::/64 -test -firewall
```

下列命令分别运行。仅加载可信配置。认证为可选项，对所有原生代理生效，不保护静态端口映射。认证示例从管理员进程的 VP_PASSWORD 读取密码，支持 SOCKS5 用户名密码与 HTTP Basic。两种认证均不加密代理链路上的密码。也可在受保护的本地配置中用 password 代替 passwordEnv。环境变量名须以 VP_ 开头，切勿提交密钥。

上游示例连接 Windows 虚拟网卡上的 10.66.0.1:10808，请允许虚拟对端访问该服务。-firewall 只管理静态映射。upstreams 数组按从近到远的顺序连接，可混合 HTTP CONNECT 和 SOCKS5，每一跳能单独设置 auth。链路失败不会直连目标。UDP 支持直连或单跳 SOCKS5，要求上游返回控制服务器 IP 或未指定地址。HTTP 或多跳链会拒绝 UDP ASSOCIATE。不支持 SOCKS BIND 和协议分片。

每次运行使用一种虚拟地址族。IPv6 使用 ULA /64 至 /126，自定义地址默认 /64，带端口时用方括号。代理访问外部目标可独立选择 IPv4 或 IPv6。只接受已配置的 host 客户端。直连模式排除回环和虚拟 peer 目标。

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

## 异常退出与恢复

使用 -firewall 创建规则时，会有第二个 VirtualPeer.exe 等待管道关闭。结束主进程后，它清理程序管理的防火墙规则并自行退出，不注册系统服务、启动项或计划任务。若两者一起被杀或突然断电，规则可能留到下次以管理员权限启动时清理，即使下次未带 -firewall 也会检查。单实例锁防止清理期间新旧进程互相干扰。停用程序后可手动运行 `VirtualPeer.exe -cleanup-firewall`。

不卸载共享 Wintun 驱动，不删除 Windows 网络历史，不回滚明确设置的网络类别，不清理手动创建的规则。

## 构建

Linux 下准备 Go 1.24.5 或兼容版本、curl、zip、unzip 和 sha256sum。运行 `go test ./...` 和 `bash scripts/package.sh`。脚本校验 Wintun 压缩包并将成品写入 dist。可设置 WINTUN_ZIP 指向本地文件。驱动、UAC 和防火墙需在 Windows 实测。

[更新记录](CHANGELOG.md) · [安全说明](SECURITY.md) · [第三方许可](THIRD_PARTY_NOTICES.md)

[MIT License](LICENSE)
