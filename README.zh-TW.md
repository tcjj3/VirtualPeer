# VirtualPeer

[English](README.md) · [简体中文](README.zh-CN.md) · 繁體中文

當其他裝置能存取 Windows 電腦上的服務，這台電腦卻無法連線時，可讓用戶端透過虛擬節點連回本機。支援離線執行，無需虛擬機器、WSL 或第二台裝置。

## 快速啟動 · Windows x64

1. 從[發行頁面](https://github.com/tcjj3/VirtualPeer/releases)下載 Windows 壓縮檔並完整解壓縮。未簽章的 EXE 與 wintun.dll 須放在同一目錄。
2. 執行 check.cmd 並確認 UAC 提示。看到 `PASS round trip` 表示暫時回應服務的往返測試成功。
3. 執行第一行指令，等系統管理員視窗顯示 Ready。啟動監聽 10.253.0.1:8000 的 HTTP 服務，在另一個視窗執行第二行指令。

```cmd
VirtualPeer.exe -tcp 18000:8000,10810 -firewall
curl.exe --noproxy "*" http://10.253.0.2:18000/
```

對應格式為「虛擬連接埠:實際連接埠」，單一數字表示相同連接埠。若已有 SOCKS5 服務，可將用戶端的 Proxy 設為 10.253.0.2:10810。

## 內建代理與選用 JSON 設定檔

```cmd
VirtualPeer.exe -proxy socks5://1080 -proxy http://8080
VirtualPeer.exe -config virtualpeer.example.json
```

兩行指令分開執行。第一行會在首個 peer 啟動兩個代理。第二行讀取[範例設定](virtualpeer.example.json)。按兩下 start-config.cmd，首次執行會複製為 virtualpeer.json，編輯副本後重新啟動。命令列明確指定的參數優先，-proxy 會取代整份 proxies 清單。位址與對應使用逗號分隔的字串，代理使用陣列。僅啟動代理時不會預設轉送 TCP 8080。

每個監聽端點指定一種通訊協定。HTTP 支援一般要求與 HTTPS CONNECT 通道，不解密 TLS。內建 SOCKS5 支援 CONNECT 和 UDP ASSOCIATE。用戶端須維持 TCP 控制連線，將資料送往協商取得的虛擬 IP 及動態 UDP 連接埠，無需另加 -udp。以 -tcp 轉送第三方 SOCKS 服務時不會改寫協商結果。

## 驗證、上游與 IPv6

```cmd
VirtualPeer.exe -config authenticated.example.json
VirtualPeer.exe -config upstream.example.json
VirtualPeer.exe -config ipv6.example.json
VirtualPeer.exe -subnet fd66:42::/64 -test -firewall
```

各行指令分開執行。只載入可信任的設定檔。選用的驗證套用至所有內建代理，不保護靜態連接埠對應。驗證範例從系統管理員程序的 VP_PASSWORD 讀取密碼，支援 SOCKS5 帳密與 HTTP Basic。兩種驗證都不加密代理連線上的密碼。可在受保護的本機設定檔以 password 取代 passwordEnv。環境變數名稱須以 VP_ 開頭，請勿提交密碼。

上游範例連至 Windows 虛擬介面的 10.66.0.1:10808，請允許虛擬節點存取該服務。-firewall 僅管理靜態對應。upstreams 陣列依序由近到遠連線，可混用 HTTP CONNECT 和 SOCKS5，每一跳可個別設定 auth。失敗時不會直接連往目標。UDP 支援直連或單跳 SOCKS5，上游須回傳控制伺服器 IP 或未指定位址。HTTP 或多跳鏈會拒絕 UDP ASSOCIATE。不支援 SOCKS BIND 和通訊協定分段。

每次執行使用一種虛擬位址族。IPv6 使用 ULA /64 至 /126，自訂位址預設 /64，指定連接埠時使用方括號。外部目標可獨立使用 IPv4 或 IPv6。僅接受已設定的 host 用戶端。直接連線時排除回送與虛擬 peer 目標。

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

## 多重位址與 UDP

同一私有網段的多個位址用半形逗號分隔。一個 host 可供多個 peer 使用。兩邊數量相同時依序配對。其他組合請使用 peerIP:連接埠=hostIP:連接埠 指定。每個 peer 使用獨立通訊協定堆疊，額外的 Windows 位址使用 SkipAsSource。

```cmd
VirtualPeer.exe -tcp 1080:10808 -udp 1080:10808 -firewall

VirtualPeer.exe -host "10.66.0.1,10.66.0.2" -peer "10.66.0.11,10.66.0.12" -tcp 1080:10808 -udp 5353:53 -firewall

VirtualPeer.exe -host 10.66.0.1 -peer "10.66.0.11,10.66.0.12" -tcp "10.66.0.11:1080=10.66.0.1:10808,10.66.0.12:1080=10.66.0.1:10809" -profile private
```

範例請分開執行。單獨使用 -udp 不會啟動 TCP 8080。每個 UDP 監聽端點最多保留 512 個用戶端工作階段，閒置 60 秒後釋放。回應須來自指定的後端位址與連接埠。靜態對應不會改寫動態協商的連接埠。自我測試會驗證第一對位址的 TCP 和 UDP。

## 自訂 IPv4 位址

選擇未使用的私有網段。`-host` 是 Windows 虛擬介面位址，後端服務繫結於此。用戶端連線至 `-peer`。指定任一或兩個位址而省略 -subnet 時自動採用 /24。主機與節點預設取第一、第二個可用位址，遇到衝突時調整未指定的一端。可用 -subnet 指定對齊的 /24 至 /30 網段，兩端須在同一網段內。舊指令仍沿用 /30。下例將 172.29.42.99:10810 轉送到 172.29.42.10:10810。

```cmd
VirtualPeer.exe -host 172.29.42.10 -peer 172.29.42.99 -tcp 8000,10810 -profile private
VirtualPeer.exe -peer 192.168.240.88 -test -firewall
```

## 原理與疑難排解

用戶端連到 Wintun 後方的 gVisor 虛擬節點 10.253.0.2。節點建立第二條 TCP 連線，連回主機 10.253.0.1。僅監聽 127.0.0.1 的服務無法接收。建議繫結虛擬介面位址，避免對公用網路開放。

* start.cmd 轉送 8000、10810，透過 -firewall 僅允許虛擬節點從該介面連入對應的後端連接埠。
* start-private.cmd 使用 -profile private 套用現有私人網路規則。預設 keep，可指定 public，結束時不還原網路類別。
* -subnet 可改用未占用的私有 IPv4 /24–/30 網段，預設 10.253.0.0/30。-tcp 預設 8080。
* -test 執行自我測試，-trace 顯示 TCP 控制標頭，-no-uac 在權限不足時直接回報錯誤。
* 在系統管理員視窗按 Ctrl+C 停止。異常結束後可執行 VirtualPeer.exe -cleanup-firewall 清除程式建立的規則。
* 沒有 A accepted 時檢查用戶端代理與路由。B failed 時檢查後端監聽及輸入規則。B connected 後再檢查應用層通訊協定。

## 異常結束與復原

以 -firewall 建立規則時，第二個 VirtualPeer.exe 會等候管道關閉。結束主程序後，它會清除程式管理的防火牆規則並自行結束，不註冊系統服務、啟動項目或排程工作。若兩者同時被終止或突然斷電，規則可能留到下次以系統管理員權限啟動時清理，即使未指定 -firewall 也會檢查。單一執行個體鎖避免新舊程序互相干擾。停止程式後可手動執行 `VirtualPeer.exe -cleanup-firewall`。

不移除共用 Wintun 驅動程式、不刪除 Windows 網路歷史、不還原明確設定的網路類別，也不清理手動建立的規則。

## 建置

在 Linux 準備 Go 1.24.5 或相容版本、curl、zip、unzip 與 sha256sum。執行 `go test ./...` 和 `bash scripts/package.sh`。指令碼會驗證 Wintun 壓縮檔並將成品寫入 dist。可設定 WINTUN_ZIP 指向本機檔案。驅動程式、UAC 和防火牆須在 Windows 實測。

[更新紀錄](CHANGELOG.md) · [安全說明](SECURITY.md) · [第三方授權](THIRD_PARTY_NOTICES.md)

[MIT License](LICENSE)
