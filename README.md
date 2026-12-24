# RouterFlash Studio

软路由一键刷写与「通电即用」首启初始化工具（OpenWrt / iStoreOS / ImmortalWrt），纯 Go 标准库零外部依赖。

## 快速下载（Windows 11 x64 / Linux / macOS）

前往本仓库右侧 **[Releases](https://github.com/liyi10001/RouterFlash-Studio/releases)** 页面下载：
- `router-flasher-windows-amd64.exe`（便携单文件，双击自动打开 `http://127.0.0.1:8787`）
- `router-flasher-linux-amd64` / `router-flasher-darwin-arm64`
- `SHA256SUMS.txt`（官方校验值）

## 核心功能（v0.4.0）

- **在线同步官方最新直链与 SHA256**：自动解析 OpenWrt / ImmortalWrt（含 `sha256sums`）与 iStoreOS 官方最新镜像链接。
- **镜像解析器（`.img` / `.img.gz`）**：纯 Go 解析 GPT / MBR 分区表、UEFI / BIOS 引导模式、FAT / ext4 / SquashFS 文件系统签名与解压后真实大小。
- **首启配置与离线注入 `/etc/uci-defaults/99-routerflash-init`**：
  - 主路由 DHCP / PPPoE 拨号 / 旁路由（关 DHCP + 指网关与 DNS）
  - **默认全面关闭 IPv6**（`lan.ipv6`、`delegate`、`ip6assign`、`wan.ipv6`、`wan6`、`ra`、`dhcpv6`、`ndp`、`filter_aaaa`）
  - LAN 管理 IP、root 密码、主机名、时区、国内镜像源（清华 / 中科大 / 阿里云）、自动装中文包、SSH、自定义命令
  - 自动探测 `debugfs` / WSL 后端对 **ext4 分区离线注入**（写入副本 `*-routerflash.img` 并回读 SHA256 校验）；对 SquashFS 或无后端环境自动生成**便携首启包**与一键导入命令。
- **安全写入引擎**：
  - 默认启用 **安全演练模式（Dry-Run）**，不触碰实体磁盘；
  - Windows 实机写入需三重确认：**管理员权限 + 风险勾选 + 手动输入 `FLASH PhysicalDriveN`**，并二次校验非系统盘、非启动盘、USB/SD 总线及容量匹配；
  - 边解压边写入（4 MiB 对齐，零额外临时大文件）、写缓存刷新、头部 1 MiB 回读 SHA256 校验、实时进度/速度/ETA、取消任务与一键安全弹出。

## 从源码构建

```bash
go test -v ./...
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o bin/router-flasher-windows-amd64.exe .
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dist/router-flasher-linux-amd64 .
```
