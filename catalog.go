package main

// FirmwareEntry describes a downloadable router firmware image.
type FirmwareEntry struct {
	ID          string `json:"id"`
	Distro      string `json:"distro"`      // openwrt | istoreos | immortalwrt
	DistroLabel string `json:"distroLabel"` // Display name
	Device      string `json:"device"`      // e.g. x86-64 / NanoPi R4S
	Target      string `json:"target"`      // e.g. x86/64, rockchip/armv8
	BootMode    string `json:"bootMode"`    // UEFI | BIOS | SD/eMMC
	Filesystem  string `json:"filesystem"`  // squashfs | ext4
	Version     string `json:"version"`
	Filename    string `json:"filename"`
	DownloadURL string `json:"downloadUrl"`
	SHA256      string `json:"sha256,omitempty"`
	SizeHint    string `json:"sizeHint"`
	InitSupport bool   `json:"initSupport"` // Supports first-boot uci-defaults injection
	Notes       string `json:"notes"`
}

func defaultCatalog() []FirmwareEntry {
	return []FirmwareEntry{
		{
			ID:          "istoreos-x86-efi-squashfs",
			Distro:      "istoreos",
			DistroLabel: "iStoreOS",
			Device:      "x86-64 软路由 (通用)",
			Target:      "x86/64",
			BootMode:    "UEFI",
			Filesystem:  "squashfs",
			Version:     "24.10 LTS",
			Filename:    "istoreos-24.10-x86-64-squashfs-combined-efi.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/x86_64_efi/",
			SizeHint:    "~150 MB",
			InitSupport: true,
			Notes:       "自带中文和软件商店，新手首选。SquashFS 支持一键重置恢复出厂。",
		},
		{
			ID:          "istoreos-x86-efi-ext4",
			Distro:      "istoreos",
			DistroLabel: "iStoreOS",
			Device:      "x86-64 软路由 (通用)",
			Target:      "x86/64",
			BootMode:    "UEFI",
			Filesystem:  "ext4",
			Version:     "24.10 LTS",
			Filename:    "istoreos-24.10-x86-64-ext4-combined-efi.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/x86_64_efi/",
			SizeHint:    "~150 MB",
			InitSupport: true,
			Notes:       "ext4 分区方便直接扩容与离线编辑配置文件。",
		},
		{
			ID:          "openwrt-x86-efi-squashfs",
			Distro:      "openwrt",
			DistroLabel: "OpenWrt 官方",
			Device:      "x86-64 软路由 (通用)",
			Target:      "x86/64",
			BootMode:    "UEFI",
			Filesystem:  "squashfs",
			Version:     "24.10",
			Filename:    "openwrt-24.10-x86-64-generic-squashfs-combined-efi.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/",
			SizeHint:    "~18 MB",
			InitSupport: true,
			Notes:       "最纯净的官方系统，搭配本工具的首启脚本自动换源、装中文包。",
		},
		{
			ID:          "openwrt-x86-bios-squashfs",
			Distro:      "openwrt",
			DistroLabel: "OpenWrt 官方",
			Device:      "x86-64 软路由 (老主板)",
			Target:      "x86/64",
			BootMode:    "BIOS",
			Filesystem:  "squashfs",
			Version:     "24.10",
			Filename:    "openwrt-24.10-x86-64-generic-squashfs-combined.img.gz",
			DownloadURL: "https://downloads.openwrt.org/releases/",
			SizeHint:    "~18 MB",
			InitSupport: true,
			Notes:       "适用于不支持 UEFI 的传统 Legacy BIOS 工控机/老电脑。",
		},
		{
			ID:          "immortalwrt-x86-efi-squashfs",
			Distro:      "immortalwrt",
			DistroLabel: "ImmortalWrt",
			Device:      "x86-64 软路由 (通用)",
			Target:      "x86/64",
			BootMode:    "UEFI",
			Filesystem:  "squashfs",
			Version:     "24.10",
			Filename:    "immortalwrt-24.10-x86-64-generic-squashfs-combined-efi.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/",
			SizeHint:    "~32 MB",
			InitSupport: true,
			Notes:       "国内生态友好，默认带中文与常用驱动。",
		},
		{
			ID:          "istoreos-r4s",
			Distro:      "istoreos",
			DistroLabel: "iStoreOS",
			Device:      "NanoPi R4S (4GB)",
			Target:      "rockchip/armv8",
			BootMode:    "TF 卡启动",
			Filesystem:  "squashfs",
			Version:     "24.10 LTS",
			Filename:    "istoreos-24.10-r4s-squashfs.img.gz",
			DownloadURL: "https://fw.koolcenter.com/iStoreOS/r4s/",
			SizeHint:    "~140 MB",
			InitSupport: true,
			Notes:       "双千兆经典 ARM 软路由，写入 TF 卡插卡开机即可。",
		},
		{
			ID:          "immortalwrt-r5s",
			Distro:      "immortalwrt",
			DistroLabel: "ImmortalWrt",
			Device:      "NanoPi R5S",
			Target:      "rockchip/armv8",
			BootMode:    "TF/eMMC",
			Filesystem:  "squashfs",
			Version:     "24.10",
			Filename:    "immortalwrt-24.10-rockchip-armv8-friendlyarm_nanopi-r5s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/",
			SizeHint:    "~30 MB",
			InitSupport: true,
			Notes:       "双 2.5G + 千兆网口，适合家庭千兆以上宽带。",
		},
		{
			ID:          "immortalwrt-r6s",
			Distro:      "immortalwrt",
			DistroLabel: "ImmortalWrt",
			Device:      "NanoPi R6S",
			Target:      "rockchip/armv8",
			BootMode:    "TF/eMMC",
			Filesystem:  "squashfs",
			Version:     "24.10",
			Filename:    "immortalwrt-24.10-rockchip-armv8-friendlyarm_nanopi-r6s-squashfs-sysupgrade.img.gz",
			DownloadURL: "https://downloads.immortalwrt.org/releases/",
			SizeHint:    "~30 MB",
			InitSupport: true,
			Notes:       "RK3588S 高性能 ARM 软路由，2.5G 网口跑满无压力。",
		},
	}
}
