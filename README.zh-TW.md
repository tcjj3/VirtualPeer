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

對應格式為「虛擬連接埠:實際連接埠」，單一數字表示相同連接埠。若已有 SOCKS5 服務，可將用戶端的 Proxy 設為 10.253.0.2:10810。支援 TCP CONNECT，不提供代理服務或 UDP 轉送。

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

## 建置

在 Linux 準備 Go 1.24.5 或相容版本、curl、zip、unzip 與 sha256sum。執行 `go test ./...` 和 `bash scripts/package.sh`。指令碼會驗證 Wintun 壓縮檔並將成品寫入 dist。可設定 WINTUN_ZIP 指向本機檔案。驅動程式、UAC 和防火牆須在 Windows 實測。

[更新紀錄](CHANGELOG.md) · [安全說明](SECURITY.md) · [第三方授權](THIRD_PARTY_NOTICES.md)

[MIT License](LICENSE)
