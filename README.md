# RouterFlash Studio

软路由一键刷写与「通电即用」首启初始化工具（OpenWrt / iStoreOS / ImmortalWrt）。

## 快速下载（Windows 11 x64）

前往本仓库右侧 **[Releases](https://github.com/liyi10001/RouterFlash-Studio/releases)** 页面下载：
- `router-flasher-windows-amd64.exe`（便携单文件，Surface Laptop 3 直接双击运行）
- `RouterFlash-Studio.zip`（完整压缩包，含 Windows/Linux 可执行文件、源码和离线预览页）

## 功能特性

- 内置 **iStoreOS / OpenWrt / ImmortalWrt** 常见型号目录（x86-64 UEFI/BIOS、SquashFS/ext4、NanoPi R4S/R5S/R6S）
- 实时生成 **`/etc/uci-defaults/99-routerflash-init`** 通电即用首启脚本：
  - 主路由 DHCP / PPPoE 拨号 / 旁路由（关 DHCP + 指网关与 DNS）
  - LAN 管理 IP、后台密码、主机名、时区
  - 国内软件源镜像替换（清华 / 中科大 / 阿里云）
  - 联网后自动安装 LuCI 中文语言包、启用 SSH、关闭 IPv6（可选）
  - 自定义首启命令扩展口
- 跨平台可移动磁盘检测（自动过滤系统盘）
- 当前版本（`v0.1.0-mvp`）默认启用 **安全演练模式（Dry-Run）**，不会对实体磁盘执行擦写。

## 从源码构建

```bash
go test -v ./...
go build -o dist/router-flasher .
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/router-flasher-windows-amd64.exe .
```
