package main

import (
	"testing"
)

func TestLatestSemverFromHTML(t *testing.T) {
	html := `
		<a href="23.05.4/">23.05.4/</a>
		<a href="24.10.0/">24.10.0/</a>
		<a href="25.12.7/">25.12.7/</a>
		<a href="25.12.10/">25.12.10/</a>
		<a href="25.12.0-rc1/">25.12.0-rc1/</a>
	`
	got, err := latestSemverFromHTML(html)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "25.12.10" {
		t.Fatalf("expected 25.12.10, got %s", got)
	}
	got24, err := latestSemverFromHTML(html, "24.10")
	if err != nil || got24 != "24.10.0" {
		t.Fatalf("expected 24.10.0 for branch filter, got %s (err=%v)", got24, err)
	}
}

func TestParseSHA256SumsAndMatch(t *testing.T) {
	txt := `
# comment
774ebdb6b35f7fc3e02f2ad6a5461854e90175c94ce896ac7ab5a960819f20a1 *openwrt-25.12.7-x86-64-generic-ext4-combined-efi.img.gz
8369dc90aa70cc2b6c8af5001535b74ee6687d0e4bd47c194999b6a71253fb10  openwrt-25.12.7-x86-64-generic-squashfs-combined-efi.img.gz
badline
`
	sums := parseSHA256Sums(txt)
	if len(sums) != 2 {
		t.Fatalf("expected 2 parsed sums, got %d", len(sums))
	}
	fname, sha, ok := matchSumKey(sums, "x86-64-generic", "squashfs", "combined-efi.img.gz")
	if !ok || fname != "openwrt-25.12.7-x86-64-generic-squashfs-combined-efi.img.gz" {
		t.Fatalf("unexpected match: %v %s", ok, fname)
	}
	if sha != "8369dc90aa70cc2b6c8af5001535b74ee6687d0e4bd47c194999b6a71253fb10" {
		t.Fatalf("unexpected sha: %s", sha)
	}
}

func TestPickLatestIStoreOSFilename(t *testing.T) {
	html := `
		<a href="istoreos-25.12.6-2026110611-x86-64-squashfs-combined-efi.img.gz">old</a>
		<a href="istoreos-25.12.6-2026112721-x86-64-squashfs-combined-efi.img.gz">new</a>
		<a href="istoreos-25.12.6-2026112721-x86-64-ext4-combined-efi.img.gz">ext4</a>
		<a href="istoreos-21.02.1-2022041121-x86-64-generic-squashfs-combined-efi.img.gz">ancient</a>
	`
	fname, ver, err := pickLatestIStoreOSFilename(html, "squashfs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fname != "istoreos-25.12.6-2026112721-x86-64-squashfs-combined-efi.img.gz" {
		t.Fatalf("unexpected filename: %s", fname)
	}
	if ver != "25.12.6-2026112721" {
		t.Fatalf("unexpected version: %s", ver)
	}
}

func TestMatchSumSuffixNoCollision(t *testing.T) {
	sums := map[string]string{
		"openwrt-25.12.7-rockchip-armv8-friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz":            "aaa",
		"openwrt-25.12.7-rockchip-armv8-friendlyarm_nanopi-r2s-plus-squashfs-sysupgrade.img.gz":       "bbb",
		"openwrt-25.12.7-rockchip-armv8-friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz":            "ccc",
		"openwrt-25.12.7-rockchip-armv8-friendlyarm_nanopi-r4s-enterprise-squashfs-sysupgrade.img.gz": "ddd",
	}
	name, sha, ok := matchSumSuffix(sums, "friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz")
	if !ok || sha != "aaa" || name != "openwrt-25.12.7-rockchip-armv8-friendlyarm_nanopi-r2s-squashfs-sysupgrade.img.gz" {
		t.Fatalf("R2S suffix match collided: %v %s %s", ok, name, sha)
	}
	_, sha4, ok4 := matchSumSuffix(sums, "friendlyarm_nanopi-r4s-squashfs-sysupgrade.img.gz")
	if !ok4 || sha4 != "ccc" {
		t.Fatalf("R4S suffix match collided: %v %s", ok4, sha4)
	}
}
