# RouterFlash Studio

极简 3 步软路由一键刷写与「通电即用」首启初始化工具（OpenWrt / iStoreOS / ImmortalWrt），纯 Go 标准库零外部依赖，Windows 无黑框便携单文件。

## 快速下载（Windows 11 x64 / Linux / macOS）

前往本仓库右侧 **[Releases](https://github.com/liyi10001/RouterFlash-Studio/releases)** 页面下载：
- `router-flasher-windows-amd64.exe`（便携单文件，无黑框 `-H=windowsgui`，双击自动打开 `http://127.0.0.1:8787`）
- `router-flasher-linux-amd64` / `router-flasher-darwin-arm64`
- `SHA256SUMS.txt`

## 核心功能（v0.9.0）

- **极简 3 步新手界面**：自动同步官方直链、自动识别已下载镜像、提权重启自动记住选择（`localStorage`）、写完弹出「下一步怎么做」引导卡。
- **在线分支切换与官方 SHA256**：支持 **稳态 `24.10`**（推荐，与现网同代）与 **最新 `25.12`** 一键切换；内置 **x86-64 (UEFI/BIOS)** 与 **友善 NanoPi 全系（R2S / R2S Plus / R2C / R3S / R4S / R4SE / R5S / R5C / R6S / R6C / R76S）** 38 个精确匹配预设。
- **写卡后自动扩满整张卡（弹出即满血）**：纯 Go 在写入校验完成后自动把 MBR / GPT 第 2 分区拉满至磁盘末尾（留 `1 MiB` 安全余量，保持 `PARTUUID` 不变，GPT 重算 CRC32 并迁移备份表）；`SquashFS` 首次通电自动初始化为满血大容量 `overlay`。
- **真机实测黄金模板**：内置「一楼 R5C (`192.168.50.2`)」「二楼 R2S (`192.168.50.3`)」模板——旁路由接管 DHCP、**全面关闭 IPv6（含删除 `ula_prefix` 与 `filter_aaaa`）**、**全网口盲插（并入 `br-lan` 删除 `wan`/`wan6`）**、**稳态加速（`FullCone NAT` + 硬件流量卸载 + 数据包引导）**。
- **三重安全保护与零断网自救**：
  - 写卡前自动排除系统盘/启动盘 + 管理员权限 + 风险勾选 + 手动口令确认 + **全量回读 SHA256 校验** + **一键安全弹出**；
  - 兼容 `opkg`（`24.10`）与 `apk`（`25.12`）双包管理器；
  - 首启改配置前自动备份 `/etc/config/{network,dhcp,firewall}` 到 `/root/routerflash-backup/`，并提供离线一键还原脚本 **`/root/restore-original.sh`**。
- **纯净 PassWall + HTTPS DNS 代理一键就绪助手（`/root/setup-passwall.sh`）**：自动按分支/架构（`24.10 opkg` / `25.12 apk`）从官方 `openwrt-passwall-build` 安装 `https-dns-proxy` + `chinadns-ng` + `xray-core` + `luci-app-passwall`（中文），预置阿里 DoH（`5053`）+ DNSPod DoH（`5054`）、`ChinaDNS-NG`、过滤代理 IPv6、远程 `1.1.1.1`（TCP）与大陆直连分流——**不含任何节点/订阅**，打开后台粘贴节点即可用！
- **完美处理 OpenWrt `fwtool` 尾巴**：禁用 `gzip.Multistream`，兼容所有官方 `sysupgrade.img.gz` 镜像。

## 全新硬路由 + 新软路由 · 零冲突上线顺序

按 **`1 配硬路由(关IPv6) → 2 单机导入软路由 → 3 关硬路由 DHCP → 4 接上线`** 执行，全程零抢 DHCP、零 IPv6 泄漏、零冲突：

1. **先配好新硬路由**：接光猫正常拨号、设好 Wi-Fi、定好 LAN IP（如 `192.168.50.1`），顺手把新硬路由的 **IPv6 关掉**（**DHCP 先留着别急关**）；
2. **新软路由先单机导入配置（不接硬路由）**：新卡插进新软路由通电，网线直连 **电脑 ↔ 新软路由**，等 `http://192.168.1.1` 能打开后，在 `C:\Users\lizi1\Downloads\RouterFlash-Studio` 地址栏输入 `cmd` 回车，粘贴工具复制出的 **一键导入命令** 回车（默认无密码直接回车）——重启后自动变成 `192.168.50.2`（或 `.3`），先拔掉和电脑的线；
3. **去新硬路由关闭 DHCP**：登录硬路由后台（`192.168.50.1`）关闭 **DHCP 服务器**（确认 IPv6 仍是关闭）；
4. **插线合体**：用一根网线连 **新硬路由 LAN ↔ 新软路由任意网口**（已全网口盲插），手机/电脑重连 Wi-Fi 即可自动获取纯 IPv4 地址、网关与 DNS；
5. **一键装好纯净 PassWall + DoH（只差粘贴节点！）**：软路由联网后，在电脑 `cmd` 执行 `ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL root@192.168.50.3 "sh /root/setup-passwall.sh"`，完成后打开「服务 → PassWall」粘贴你的节点并启用保存即可。

> **替换旧卡提示**：如果硬路由已经关好 DHCP 和 IPv6，不用改硬路由——只需**先拔下旧卡收好**，新卡单机导入完配置后再插回硬路由即可。
> **离线回退**：配置异常时进软路由终端执行 `sh /root/restore-original.sh` 即可立即恢复修改前配置。

## 从源码构建

```bash
go test -v ./...
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o bin/router-flasher-windows-amd64.exe .
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dist/router-flasher-linux-amd64 .
```
