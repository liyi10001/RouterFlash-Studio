package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildSyntheticMBRImage(fsType string) []byte {
	// 2 MiB raw image: sector 0 MBR, partition 1 at LBA 2048 (1 MiB) size 1 MiB.
	img := make([]byte, 2*1024*1024)
	img[510] = 0x55
	img[511] = 0xAA

	// Partition entry 1 (offset 446)
	ent := img[446 : 446+16]
	ent[4] = 0x83 // Linux
	binary.LittleEndian.PutUint32(ent[8:12], 2048)
	binary.LittleEndian.PutUint32(ent[12:16], 2048)

	partOff := 2048 * 512
	switch fsType {
	case "squashfs":
		copy(img[partOff:partOff+4], []byte("hsqs"))
	case "ext4":
		img[partOff+1080] = 0x53
		img[partOff+1081] = 0xEF
	}
	return img
}

func TestInspectRawMBRSquashFS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "openwrt-test.img")
	img := buildSyntheticMBRImage("squashfs")
	if err := os.WriteFile(path, img, 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := inspectImageFile(path)
	if err != nil {
		t.Fatalf("inspectImageFile failed: %v", err)
	}
	if info.Compressed {
		t.Fatal("expected uncompressed raw image")
	}
	if info.PartitionTable != "MBR" || info.BootMode != "BIOS/MBR" {
		t.Fatalf("unexpected table/mode: %s / %s", info.PartitionTable, info.BootMode)
	}
	if info.RootFS != "squashfs" {
		t.Fatalf("expected squashfs, got %s", info.RootFS)
	}
	if len(info.Partitions) != 1 || info.Partitions[0].Filesystem != "squashfs" {
		t.Fatalf("unexpected partitions: %+v", info.Partitions)
	}
}

func TestInspectGzipMBRext4(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "istoreos-test.img.gz")
	raw := buildSyntheticMBRImage("ext4")

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := inspectImageFile(path)
	if err != nil {
		t.Fatalf("inspectImageFile gzip failed: %v", err)
	}
	if !info.Compressed {
		t.Fatal("expected compressed=true")
	}
	if info.UncompressedBytes != int64(len(raw)) {
		t.Fatalf("expected uncompressed %d, got %d", len(raw), info.UncompressedBytes)
	}
	if info.RootFS != "ext4" {
		t.Fatalf("expected ext4, got %s", info.RootFS)
	}
}

func TestInspectGPTImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "uefi-test.img")
	img := make([]byte, 2*1024*1024)
	// Protective MBR
	img[510] = 0x55
	img[511] = 0xAA
	img[446+4] = 0xEE
	// GPT header at LBA 1 (512)
	copy(img[512:520], []byte("EFI PART"))
	binary.LittleEndian.PutUint64(img[512+72:512+80], 2)   // entry LBA
	binary.LittleEndian.PutUint32(img[512+80:512+84], 4)   // num entries
	binary.LittleEndian.PutUint32(img[512+84:512+88], 128) // entry size
	// Entry 0: EFI System Partition at LBA 2048..3071
	ent0 := img[1024 : 1024+128]
	efiGUID := []byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}
	copy(ent0[0:16], efiGUID)
	binary.LittleEndian.PutUint64(ent0[32:40], 2048)
	binary.LittleEndian.PutUint64(ent0[40:48], 3071)
	// Put FAT32 marker in partition 0 boot sector
	p0 := 2048 * 512
	img[p0+510] = 0x55
	img[p0+511] = 0xAA
	copy(img[p0+82:p0+87], []byte("FAT32"))

	if err := os.WriteFile(path, img, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := inspectImageFile(path)
	if err != nil {
		t.Fatalf("inspectImageFile GPT failed: %v", err)
	}
	if info.PartitionTable != "GPT" || info.BootMode != "UEFI/GPT" {
		t.Fatalf("expected GPT / UEFI/GPT, got %s / %s", info.PartitionTable, info.BootMode)
	}
	if len(info.Partitions) != 1 || info.Partitions[0].Filesystem != "fat" || info.Partitions[0].TypeDesc != "EFI System" {
		t.Fatalf("unexpected GPT partition: %+v", info.Partitions)
	}
}

func TestInspectGzipWithFwtoolTrailer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "immortalwrt-sysupgrade.img.gz")
	raw := buildSyntheticMBRImage("squashfs")

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	// Simulate OpenWrt/ImmortalWrt fwtool metadata trailer appended after gzip EOF.
	buf.WriteString(`{"metadata_version":"1.1","supported_devices":["friendlyarm,nanopi-r5c"]}` + "\nFWx0")

	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := inspectImageFile(path)
	if err != nil {
		t.Fatalf("expected fwtool trailer to be ignored, got error: %v", err)
	}
	if info.UncompressedBytes != int64(len(raw)) {
		t.Fatalf("expected uncompressed %d, got %d", len(raw), info.UncompressedBytes)
	}
	if info.RootFS != "squashfs" {
		t.Fatalf("expected squashfs, got %s", info.RootFS)
	}
}
