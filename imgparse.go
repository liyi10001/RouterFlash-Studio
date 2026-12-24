package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// PartitionInfo describes a parsed MBR or GPT partition inside a firmware image.
type PartitionInfo struct {
	Index      int    `json:"index"`
	Name       string `json:"name,omitempty"`
	TypeDesc   string `json:"typeDesc"`
	Filesystem string `json:"filesystem"` // fat | ext4 | squashfs | unknown
	StartLBA   uint64 `json:"startLba"`
	Sectors    uint64 `json:"sectors"`
	OffsetByte uint64 `json:"offsetByte"`
	SizeBytes  uint64 `json:"sizeBytes"`
	SizeHuman  string `json:"sizeHuman"`
}

// ImageInfo summarizes a local raw (.img) or gzip-compressed (.img.gz) router firmware image.
type ImageInfo struct {
	Path               string          `json:"path"`
	Compressed         bool            `json:"compressed"`
	FileSizeBytes      int64           `json:"fileSizeBytes"`
	FileSizeHuman      string          `json:"fileSizeHuman"`
	UncompressedBytes  int64           `json:"uncompressedBytes"`
	UncompressedHuman  string          `json:"uncompressedHuman"`
	PartitionTable     string          `json:"partitionTable"` // GPT | MBR | Unknown
	BootMode           string          `json:"bootMode"`       // UEFI/GPT | BIOS/MBR | Unknown
	RootFS             string          `json:"rootFs"`         // ext4 | squashfs | unknown
	DirectInjectAdvice string          `json:"directInjectAdvice"`
	Partitions         []PartitionInfo `json:"partitions"`
}

// inspectImageFile inspects a local .img or .img.gz file without modifying it.
// For .img.gz, it streams through gzip once to determine exact uncompressed size and reads
// header/partition signatures for MBR/GPT and filesystem detection.
func inspectImageFile(path string) (*ImageInfo, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("请提供有效的本地镜像路径")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法访问镜像文件: %w", err)
	}
	if st.IsDir() {
		return nil, errors.New("路径是一个目录，请选择 .img 或 .img.gz 镜像文件")
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开镜像文件失败: %w", err)
	}
	defer f.Close()

	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return nil, fmt.Errorf("读取镜像文件头失败: %w", err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	compressed := magic[0] == 0x1f && magic[1] == 0x8b
	info := &ImageInfo{
		Path:           path,
		Compressed:     compressed,
		FileSizeBytes:  st.Size(),
		FileSizeHuman:  formatBytes(st.Size()),
		PartitionTable: "Unknown",
		BootMode:       "Unknown",
		RootFS:         "unknown",
	}

	if compressed {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("无效的 gzip 镜像文件: %w", err)
		}
		// OpenWrt/ImmortalWrt sysupgrade .img.gz images append fwtool metadata after the gzip stream.
		gz.Multistream(false)
		defer gz.Close()

		// Buffer first 2 MiB to parse MBR/GPT headers, then stream the rest to count exact size.
		const headerCap = 2 * 1024 * 1024
		headBuf := &bytes.Buffer{}
		lr := io.LimitReader(gz, headerCap)
		nHead, err := io.Copy(headBuf, lr)
		if err != nil {
			return nil, fmt.Errorf("读取 gzip 头部失败: %w", err)
		}
		nRest, err := io.Copy(io.Discard, gz)
		if err != nil {
			return nil, fmt.Errorf("校验 gzip 数据流失败: %w", err)
		}
		info.UncompressedBytes = nHead + nRest
		info.UncompressedHuman = formatBytes(info.UncompressedBytes)
		parsePartitionTable(headBuf.Bytes(), info)

		// Detect partition filesystem signatures by reopening gzip stream once only for targeted offsets.
		if len(info.Partitions) > 0 {
			if f2, err2 := os.Open(path); err2 == nil {
				defer f2.Close()
				if gz2, err3 := gzip.NewReader(f2); err3 == nil {
					gz2.Multistream(false)
					defer gz2.Close()
					detectFilesystemsFromStream(gz2, info)
				}
			}
		}
	} else {
		info.UncompressedBytes = st.Size()
		info.UncompressedHuman = formatBytes(st.Size())
		headSize := int64(2 * 1024 * 1024)
		if st.Size() < headSize {
			headSize = st.Size()
		}
		headBuf := make([]byte, headSize)
		if _, err := io.ReadFull(f, headBuf); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("读取镜像分区表失败: %w", err)
		}
		parsePartitionTable(headBuf, info)
		detectFilesystemsFromReaderAt(f, info)
	}

	finalizeImageAdvice(info)
	return info, nil
}

func parsePartitionTable(head []byte, info *ImageInfo) {
	if len(head) < 512 {
		return
	}
	if head[510] != 0x55 || head[511] != 0xAA {
		return
	}

	// Check for GPT protective MBR (type 0xEE) and "EFI PART" signature at LBA 1.
	hasProtective := false
	for i := 0; i < 4; i++ {
		if head[446+i*16+4] == 0xEE {
			hasProtective = true
			break
		}
	}
	if hasProtective && len(head) >= 1024 && string(head[512:520]) == "EFI PART" {
		info.PartitionTable = "GPT"
		info.BootMode = "UEFI/GPT"
		partEntryLBA := binary.LittleEndian.Uint64(head[512+72 : 512+80])
		numEntries := binary.LittleEndian.Uint32(head[512+80 : 512+84])
		entrySize := binary.LittleEndian.Uint32(head[512+84 : 512+88])
		if entrySize < 128 || entrySize > 4096 || numEntries == 0 {
			return
		}
		if numEntries > 128 {
			numEntries = 128
		}
		tableOff := partEntryLBA * 512
		idx := 0
		for i := uint32(0); i < numEntries; i++ {
			off := tableOff + uint64(i)*uint64(entrySize)
			if off+128 > uint64(len(head)) {
				break
			}
			ent := head[off : off+128]
			if isAllZero(ent[0:16]) {
				continue
			}
			startLBA := binary.LittleEndian.Uint64(ent[32:40])
			endLBA := binary.LittleEndian.Uint64(ent[40:48])
			if endLBA < startLBA {
				continue
			}
			idx++
			sectors := endLBA - startLBA + 1
			name := decodeUTF16LE(ent[56:128])
			typeDesc := classifyGPTTypeGUID(ent[0:16])
			sizeBytes := sectors * 512
			info.Partitions = append(info.Partitions, PartitionInfo{
				Index:      idx,
				Name:       name,
				TypeDesc:   typeDesc,
				Filesystem: "unknown",
				StartLBA:   startLBA,
				Sectors:    sectors,
				OffsetByte: startLBA * 512,
				SizeBytes:  sizeBytes,
				SizeHuman:  formatBytes(int64(sizeBytes)),
			})
		}
		return
	}

	// Standard MBR table.
	info.PartitionTable = "MBR"
	info.BootMode = "BIOS/MBR"
	idx := 0
	for i := 0; i < 4; i++ {
		ent := head[446+i*16 : 446+(i+1)*16]
		ptype := ent[4]
		if ptype == 0 {
			continue
		}
		startLBA := uint64(binary.LittleEndian.Uint32(ent[8:12]))
		sectors := uint64(binary.LittleEndian.Uint32(ent[12:16]))
		if sectors == 0 {
			continue
		}
		idx++
		sizeBytes := sectors * 512
		info.Partitions = append(info.Partitions, PartitionInfo{
			Index:      idx,
			TypeDesc:   classifyMBRType(ptype),
			Filesystem: "unknown",
			StartLBA:   startLBA,
			Sectors:    sectors,
			OffsetByte: startLBA * 512,
			SizeBytes:  sizeBytes,
			SizeHuman:  formatBytes(int64(sizeBytes)),
		})
	}
}

func detectFilesystemsFromReaderAt(r io.ReaderAt, info *ImageInfo) {
	var buf [2048]byte
	for i := range info.Partitions {
		off := int64(info.Partitions[i].OffsetByte)
		if info.Partitions[i].SizeBytes < 2048 {
			continue
		}
		n, _ := r.ReadAt(buf[:], off)
		if n > 0 {
			info.Partitions[i].Filesystem = probeFSSignature(buf[:n])
		}
	}
}

func detectFilesystemsFromStream(r io.Reader, info *ImageInfo) {
	var pos uint64
	var buf [2048]byte
	for i := range info.Partitions {
		target := info.Partitions[i].OffsetByte
		if target < pos || info.Partitions[i].SizeBytes < 2048 {
			continue
		}
		skip := target - pos
		if skip > 0 {
			copied, err := io.CopyN(io.Discard, r, int64(skip))
			pos += uint64(copied)
			if err != nil {
				return
			}
		}
		n, err := io.ReadFull(r, buf[:])
		pos += uint64(n)
		if n > 0 {
			info.Partitions[i].Filesystem = probeFSSignature(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// probeFSSignature checks the first 2 KiB of a partition for SquashFS, ext4, or FAT signatures.
func probeFSSignature(b []byte) string {
	// SquashFS little-endian magic "hsqs" at offset 0.
	if len(b) >= 4 && string(b[0:4]) == "hsqs" {
		return "squashfs"
	}
	// ext2/3/4 superblock magic 0xEF53 at offset 1024 + 56 = 1080.
	if len(b) >= 1082 && b[1080] == 0x53 && b[1081] == 0xEF {
		return "ext4"
	}
	// FAT16 / FAT32 boot sector markers.
	if len(b) >= 512 && b[510] == 0x55 && b[511] == 0xAA {
		if bytes.Contains(b[54:90], []byte("FAT32")) || bytes.Contains(b[54:90], []byte("FAT16")) || bytes.Contains(b[54:90], []byte("FAT12")) {
			return "fat"
		}
	}
	return "unknown"
}

func finalizeImageAdvice(info *ImageInfo) {
	hasExt4 := false
	hasSquash := false
	for _, p := range info.Partitions {
		switch p.Filesystem {
		case "ext4":
			hasExt4 = true
		case "squashfs":
			hasSquash = true
		}
	}
	switch {
	case hasSquash:
		info.RootFS = "squashfs"
		info.DirectInjectAdvice = "检测到 SquashFS 只读根分区：直接离线改写会破坏镜像校验。写盘后请使用本工具导出的一键命令导入 /etc/uci-defaults/99-routerflash-init（后续版本将支持 FAT 伴随配置包或重建 overlay）。"
	case hasExt4:
		info.RootFS = "ext4"
		info.DirectInjectAdvice = "检测到 ext4 可写根分区：适合后续通过挂载或 debugfs 直接注入 /etc/uci-defaults/99-routerflash-init，当前也可在写盘后通过导出的一键命令应用配置。"
	default:
		info.RootFS = "unknown"
		info.DirectInjectAdvice = "未能识别根分区文件系统（可能为定制固件或非标准分区表），请核对固件型号后再执行写入。"
	}
}

func classifyMBRType(t byte) string {
	switch t {
	case 0x0B, 0x0C, 0x0E:
		return "FAT/Boot"
	case 0x83:
		return "Linux"
	case 0xEF:
		return "EFI System"
	case 0xEE:
		return "GPT Protective"
	default:
		return fmt.Sprintf("Type 0x%02X", t)
	}
}

func classifyGPTTypeGUID(guid []byte) string {
	// EFI System Partition: C12A7328-F81F-11D2-BA4B-00A0C93EC93B (mixed-endian on disk)
	efi := []byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}
	if bytes.Equal(guid, efi) {
		return "EFI System"
	}
	// Linux filesystem data: 0FC63DAF-8483-4772-8E79-3D69D8477DE4
	linux := []byte{0xAF, 0x3D, 0xC6, 0x0F, 0x83, 0x84, 0x72, 0x47, 0x8E, 0x79, 0x3D, 0x69, 0xD8, 0x47, 0x7D, 0xE4}
	if bytes.Equal(guid, linux) {
		return "Linux Filesystem"
	}
	// BIOS boot partition: 21686148-6449-6E6F-744E-656564454649
	bios := []byte{0x48, 0x61, 0x68, 0x21, 0x49, 0x64, 0x6F, 0x6E, 0x74, 0x4E, 0x65, 0x65, 0x64, 0x45, 0x46, 0x49}
	if bytes.Equal(guid, bios) {
		return "BIOS Boot"
	}
	return "GPT Partition"
}

func isAllZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func decodeUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}
