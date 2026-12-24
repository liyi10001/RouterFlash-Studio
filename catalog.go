package main

// FirmwareEntry describes a downloadable router firmware image.
type FirmwareEntry struct {
	ID          string `json:"id"`
	Distro      string `json:"distro"`      // openwrt | istoreos | immortalwrt
	DistroLabel string `json:"distroLabel"` // Display name
	Device      string `json:"device"`      // e.g. x86-64 / NanoPi R2S
	Target      string `json:"target"`      // e.g. x86/64, rockchip/armv8, bcm27xx/bcm2711
	BootMode    string `json:"bootMode"`    // UEFI | BIOS | TF 卡 | TF/eMMC
	Filesystem  string `json:"filesystem"`  // squashfs | ext4
	Version     string `json:"version"`
	Filename    string `json:"filename"`
	DownloadURL string `json:"downloadUrl"`
	SHA256      string `json:"sha256,omitempty"`
	MatchSuffix string `json:"-"` // Exact suffix for matching upstream sha256sums
	SizeHint    string `json:"sizeHint"`
	InitSupport bool   `json:"initSupport"` // Supports first-boot uci-defaults injection
	Notes       string `json:"notes"`
}

func defaultCatalog() []FirmwareEntry {
	return []FirmwareEntry{
		// ==================== x86-64 软路由 ====================
		{
			ID: "istoreos-x86-efi-squashfs", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-x86-64-squashfs-combined-efi.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/x86_64_efi/", SizeHint: "~150 MB", InitSupport: true,
			Notes: "自带中文和软件商店，新手首选。SquashFS 支持一键恢复出厂。",
		},
		{
			ID: "istoreos-x86-efi-ext4", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "ext4",
			Version: "25.12 LTS", Filename: "istoreos-x86-64-ext4-combined-efi.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/x86_64_efi/", SizeHint: "~150 MB", InitSupport: true,
			Notes: "ext4 分区方便扩容与离线注入首启脚本。",
		},
		{
			ID: "istoreos-x86-bios-squashfs", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "x86-64 软路由 (老主板)", Target: "x86/64", BootMode: "BIOS", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-x86-64-squashfs-combined.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/x86_64/", SizeHint: "~150 MB", InitSupport: true,
			Notes: "适用于不支持 UEFI 的传统 Legacy BIOS 老主板/工控机。",
		},
		{
			ID: "openwrt-x86-efi-squashfs", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-x86-64-generic-squashfs-combined-efi.img.gz",
			MatchSuffix: "x86-64-generic-squashfs-combined-efi.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "最纯净的官方系统，搭配本工具首启脚本自动换源、装中文包。",
		},
		{
			ID: "openwrt-x86-efi-ext4", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "ext4",
			Version: "25.12", Filename: "openwrt-x86-64-generic-ext4-combined-efi.img.gz",
			MatchSuffix: "x86-64-generic-ext4-combined-efi.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "官方 ext4 UEFI 镜像，支持直接扩容与离线注入配置。",
		},
		{
			ID: "openwrt-x86-bios-squashfs", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "x86-64 软路由 (老主板)", Target: "x86/64", BootMode: "BIOS", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-x86-64-generic-squashfs-combined.img.gz",
			MatchSuffix: "x86-64-generic-squashfs-combined.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "适用于不支持 UEFI 的传统 Legacy BIOS 老主板。",
		},
		{
			ID: "openwrt-x86-bios-ext4", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "x86-64 软路由 (老主板)", Target: "x86/64", BootMode: "BIOS", Filesystem: "ext4",
			Version: "25.12", Filename: "openwrt-x86-64-generic-ext4-combined.img.gz",
			MatchSuffix: "x86-64-generic-ext4-combined.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "传统 BIOS + ext4 可写根分区镜像。",
		},
		{
			ID: "immortalwrt-x86-efi-squashfs", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-x86-64-generic-squashfs-combined-efi.img.gz",
			MatchSuffix: "x86-64-generic-squashfs-combined-efi.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~32 MB", InitSupport: true,
			Notes: "国内生态友好，默认带中文与常用网卡驱动。",
		},
		{
			ID: "immortalwrt-x86-efi-ext4", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "x86-64 软路由 (通用)", Target: "x86/64", BootMode: "UEFI", Filesystem: "ext4",
			Version: "25.12", Filename: "immortalwrt-x86-64-generic-ext4-combined-efi.img.gz",
			MatchSuffix: "x86-64-generic-ext4-combined-efi.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~32 MB", InitSupport: true,
			Notes: "ext4 版本方便离线注入配置与后期扩容。",
		},
		{
			ID: "immortalwrt-x86-bios-squashfs", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "x86-64 软路由 (老主板)", Target: "x86/64", BootMode: "BIOS", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-x86-64-generic-squashfs-combined.img.gz",
			MatchSuffix: "x86-64-generic-squashfs-combined.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~32 MB", InitSupport: true,
			Notes: "Legacy BIOS 引导老电脑/工控机专用。",
		},

		// ==================== 友善电子 NanoPi R2S / R2C / R3S ====================
		{
			ID: "istoreos-r2s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R2S", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r2s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r2s/", SizeHint: "~130 MB", InitSupport: true,
			Notes: "经典双千兆入门神机（RK3328），写 TF 卡插卡即用。",
		},
		{
			ID: "openwrt-r2s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R2S", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R2S 官方纯净轻量版，低功耗稳定适合当旁路由或千兆以下主路由。",
		},
		{
			ID: "immortalwrt-r2s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R2S", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R2S 国内生态版，自带中文与常用插件源。",
		},
		{
			ID: "openwrt-r2s-plus", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R2S Plus", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r2s-plus-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2s-plus-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "带板载 eMMC 升级版 R2S Plus。",
		},
		{
			ID: "immortalwrt-r2s-plus", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R2S Plus", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r2s-plus-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2s-plus-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R2S Plus（内置 eMMC）中文生态镜像。",
		},
		{
			ID: "openwrt-r2c", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R2C", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r2c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R2S 的双原生网口精简版（RTL8211F + YT8521S）。",
		},
		{
			ID: "immortalwrt-r2c", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R2C", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r2c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r2c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R2C 中文生态镜像。",
		},
		{
			ID: "istoreos-r3s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R3S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r3s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r3s/", SizeHint: "~140 MB", InitSupport: true,
			Notes: "RK3566 双千兆小钢炮，性价比高。",
		},
		{
			ID: "openwrt-r3s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R3S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r3s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r3s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R3S 官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r3s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R3S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r3s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r3s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R3S 中文生态镜像。",
		},

		// ==================== 友善电子 NanoPi R4S / R4SE / R5S / R5C ====================
		{
			ID: "istoreos-r4s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R4S (4GB)", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r4s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r4s/", SizeHint: "~140 MB", InitSupport: true,
			Notes: "双千兆经典 ARM 软路由，RK3399 性能充沛。",
		},
		{
			ID: "openwrt-r4s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R4S", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R4S 官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r4s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R4S", Target: "rockchip/armv8", BootMode: "TF 卡", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R4S 中文生态镜像。",
		},
		{
			ID: "istoreos-r4se", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R4SE", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r4se-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r4se/", SizeHint: "~140 MB", InitSupport: true,
			Notes: "R4S 企业版（自带 32GB eMMC）。",
		},
		{
			ID: "immortalwrt-r4se", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R4SE", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r4se-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r4se-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R4SE（板载 eMMC）中文生态镜像。",
		},
		{
			ID: "istoreos-r5s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R5S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r5s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r5s/", SizeHint: "~145 MB", InitSupport: true,
			Notes: "双 2.5G + 千兆网口，家庭千兆宽带首选。",
		},
		{
			ID: "openwrt-r5s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R5S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r5s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r5s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R5S 官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r5s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R5S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r5s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r5s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "双 2.5G + 千兆网口，中文生态版。",
		},
		{
			ID: "openwrt-r5c", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R5C", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r5c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r5c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "双 2.5G 迷你版，官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r5c", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R5C", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r5c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r5c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R5C 中文生态镜像。",
		},

		// ==================== 友善电子 NanoPi R6S / R6C / R76S ====================
		{
			ID: "istoreos-r6s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R6S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r6s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r6s/", SizeHint: "~150 MB", InitSupport: true,
			Notes: "RK3588S 旗舰 ARM 软路由（双 2.5G + 千兆）。",
		},
		{
			ID: "openwrt-r6s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R6S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r6s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r6s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R6S 官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r6s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R6S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r6s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r6s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "RK3588S 高性能中文生态版。",
		},
		{
			ID: "openwrt-r6c", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R6C", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r6c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r6c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R6C（RK3588S，2.5G + 千兆）官方纯净版。",
		},
		{
			ID: "immortalwrt-r6c", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R6C", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r6c-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r6c-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R6C 中文生态镜像。",
		},
		{
			ID: "istoreos-r76s", Distro: "istoreos", DistroLabel: "iStoreOS",
			Device: "NanoPi R76S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12 LTS", Filename: "istoreos-r76s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r76s/", SizeHint: "~150 MB", InitSupport: true,
			Notes: "新款 RK3576 双 2.5G 软路由。",
		},
		{
			ID: "openwrt-r76s", Distro: "openwrt", DistroLabel: "OpenWrt 官方",
			Device: "NanoPi R76S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "openwrt-rockchip-armv8-friendlyarm_nanopi-r76s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r76s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/", SizeHint: "~18 MB", InitSupport: true,
			Notes: "R76S 官方纯净镜像。",
		},
		{
			ID: "immortalwrt-r76s", Distro: "immortalwrt", DistroLabel: "ImmortalWrt",
			Device: "NanoPi R76S", Target: "rockchip/armv8", BootMode: "TF/eMMC", Filesystem: "squashfs",
			Version: "25.12", Filename: "immortalwrt-rockchip-armv8-friendlyarm_nanopi-r76s-squashfs-sysupgrade.img.gz",
			MatchSuffix: "friendlyarm_nanopi-r76s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/", SizeHint: "~30 MB", InitSupport: true,
			Notes: "R76S 中文生态镜像。",
		},
	}
}
