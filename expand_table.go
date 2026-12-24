package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
)

const sectorSize = 512

// computeMBRPartition2Expansion updates MBR sector 0 bytes in-place so the last
// Linux partition (typically #2 rootfs) extends to the end of diskBytes (minus 1 MiB margin).
// It preserves the MBR disk signature (bytes 440..443) and partition StartLBA so PARTUUID never changes.
// Returns (updatedMBR, partIndex1Based, oldSectors, newSectors, error).
func computeMBRPartition2Expansion(mbr []byte, diskBytes int64) ([]byte, int, uint64, uint64, error) {
	if len(mbr) < sectorSize {
		return nil, 0, 0, 0, errors.New("MBR 数据长度不足 512 字节")
	}
	if mbr[510] != 0x55 || mbr[511] != 0xAA {
		return nil, 0, 0, 0, errors.New("无效的 MBR 签名")
	}
	// Reject protective GPT MBR.
	for i := 0; i < 4; i++ {
		if mbr[446+i*16+4] == 0xEE {
			return nil, 0, 0, 0, errors.New("检测到 GPT 保护 MBR，请走 GPT 扩容路径")
		}
	}

	// Find the highest-startLBA active partition (and verify it is Linux type 0x83).
	targetIdx := -1
	var maxStart uint32
	for i := 0; i < 4; i++ {
		ent := mbr[446+i*16 : 446+(i+1)*16]
		ptype := ent[4]
		if ptype == 0 {
			continue
		}
		start := binary.LittleEndian.Uint32(ent[8:12])
		sectors := binary.LittleEndian.Uint32(ent[12:16])
		if sectors == 0 {
			continue
		}
		if targetIdx == -1 || start > maxStart {
			targetIdx = i
			maxStart = start
		}
	}
	if targetIdx < 0 {
		return nil, 0, 0, 0, errors.New("未找到可扩展的 MBR 分区")
	}
	ent := mbr[446+targetIdx*16 : 446+(targetIdx+1)*16]
	if ent[4] != 0x83 {
		return nil, 0, 0, 0, fmt.Errorf("末尾分区类型不是 Linux (0x83)，而是 0x%02X，已跳过自动扩容", ent[4])
	}

	startLBA := uint64(binary.LittleEndian.Uint32(ent[8:12]))
	oldSectors := uint64(binary.LittleEndian.Uint32(ent[12:16]))

	totalSectors := uint64(diskBytes / sectorSize)
	const marginSectors = 2048 // Keep 1 MiB safe tail margin.
	if totalSectors <= startLBA+oldSectors+marginSectors {
		return nil, targetIdx + 1, oldSectors, oldSectors, nil // Already expanded or insufficient free space.
	}
	newEndExclusive := totalSectors - marginSectors
	newSectors := newEndExclusive - startLBA
	// MBR sector count field is uint32 (max ~2 TiB).
	const maxUint32 = uint64(^uint32(0))
	if newSectors > maxUint32 {
		newSectors = maxUint32
	}
	if newSectors <= oldSectors+marginSectors {
		return nil, targetIdx + 1, oldSectors, oldSectors, nil
	}

	out := make([]byte, len(mbr))
	copy(out, mbr)
	binary.LittleEndian.PutUint32(out[446+targetIdx*16+12:446+targetIdx*16+16], uint32(newSectors))
	// Clear CHS end bytes to standard LBA sentinel (FE FF FF) so BIOS/Linux strictly uses LBA.
	out[446+targetIdx*16+5] = 0xFE
	out[446+targetIdx*16+6] = 0xFF
	out[446+targetIdx*16+7] = 0xFF
	return out, targetIdx + 1, oldSectors, newSectors, nil
}

// computeGPTExpansion relocates the backup GPT header/entries to the end of diskBytes,
// expands the highest-startLBA Linux partition to LastUsableLBA, and recomputes all CRC32 checksums.
// DiskGUID and every PartitionGUID stay untouched so PARTUUID never changes.
func computeGPTExpansion(primaryHeader, entries []byte, diskBytes int64) (newPrimaryHeader, newBackupHeader, newEntries []byte, backupEntriesLBA, backupHeaderLBA uint64, partIndex int, oldSectors, newSectors uint64, err error) {
	if len(primaryHeader) < sectorSize || string(primaryHeader[0:8]) != "EFI PART" {
		return nil, nil, nil, 0, 0, 0, 0, 0, errors.New("无效的 GPT 主头")
	}
	numEntries := binary.LittleEndian.Uint32(primaryHeader[80:84])
	entrySize := binary.LittleEndian.Uint32(primaryHeader[84:88])
	if entrySize < 128 || entrySize > 4096 || numEntries == 0 || numEntries > 1024 {
		return nil, nil, nil, 0, 0, 0, 0, 0, errors.New("GPT 分区表参数异常")
	}
	neededBytes := int(numEntries * entrySize)
	if len(entries) < neededBytes {
		return nil, nil, nil, 0, 0, 0, 0, 0, errors.New("GPT 分区项数组长度不足")
	}

	totalSectors := uint64(diskBytes / sectorSize)
	entrySectors := uint64((neededBytes + sectorSize - 1) / sectorSize)
	if totalSectors <= entrySectors+64 {
		return nil, nil, nil, 0, 0, 0, 0, 0, errors.New("目标磁盘容量过小")
	}

	newBackupHeaderLBA := totalSectors - 1
	newBackupEntriesLBA := newBackupHeaderLBA - entrySectors
	newLastUsableLBA := newBackupEntriesLBA - 1

	newEntries = make([]byte, neededBytes)
	copy(newEntries, entries[:neededBytes])

	// Find highest-startLBA active partition.
	targetIdx := -1
	var maxStart uint64
	for i := uint32(0); i < numEntries; i++ {
		ent := newEntries[int(i*entrySize) : int(i*entrySize)+128]
		if isAllZero(ent[0:16]) {
			continue
		}
		start := binary.LittleEndian.Uint64(ent[32:40])
		if targetIdx == -1 || start > maxStart {
			targetIdx = int(i)
			maxStart = start
		}
	}
	if targetIdx < 0 {
		return nil, nil, nil, 0, 0, 0, 0, 0, errors.New("未找到可扩展的 GPT 分区")
	}
	ent := newEntries[targetIdx*int(entrySize) : targetIdx*int(entrySize)+128]
	// Only expand Linux Filesystem Data GUID partitions.
	if classifyGPTTypeGUID(ent[0:16]) != "Linux Filesystem" {
		return nil, nil, nil, 0, 0, 0, 0, 0, fmt.Errorf("末尾 GPT 分区类型为 %s，已跳过自动扩容", classifyGPTTypeGUID(ent[0:16]))
	}

	startLBA := binary.LittleEndian.Uint64(ent[32:40])
	oldEndLBA := binary.LittleEndian.Uint64(ent[40:48])
	oldSectors = oldEndLBA - startLBA + 1

	const marginSectors = 2048
	if newLastUsableLBA <= oldEndLBA+marginSectors {
		return nil, nil, nil, 0, 0, targetIdx + 1, oldSectors, oldSectors, nil
	}
	newEndLBA := newLastUsableLBA
	newSectors = newEndLBA - startLBA + 1
	binary.LittleEndian.PutUint64(ent[40:48], newEndLBA)

	entriesCRC := crc32.ChecksumIEEE(newEntries)
	hdrSize := binary.LittleEndian.Uint32(primaryHeader[12:16])
	if hdrSize < 92 || int(hdrSize) > sectorSize {
		hdrSize = 92
	}

	newPrimaryHeader = make([]byte, sectorSize)
	copy(newPrimaryHeader, primaryHeader[:sectorSize])
	binary.LittleEndian.PutUint64(newPrimaryHeader[24:32], 1)                  // CurrentLBA
	binary.LittleEndian.PutUint64(newPrimaryHeader[32:40], newBackupHeaderLBA) // BackupLBA
	binary.LittleEndian.PutUint64(newPrimaryHeader[48:56], newLastUsableLBA)   // LastUsableLBA
	binary.LittleEndian.PutUint32(newPrimaryHeader[88:92], entriesCRC)         // PartitionEntryArrayCRC32
	binary.LittleEndian.PutUint32(newPrimaryHeader[16:20], 0)                  // Zero HeaderCRC32
	pCRC := crc32.ChecksumIEEE(newPrimaryHeader[:hdrSize])
	binary.LittleEndian.PutUint32(newPrimaryHeader[16:20], pCRC)

	newBackupHeader = make([]byte, sectorSize)
	copy(newBackupHeader, newPrimaryHeader)
	binary.LittleEndian.PutUint64(newBackupHeader[24:32], newBackupHeaderLBA)  // CurrentLBA
	binary.LittleEndian.PutUint64(newBackupHeader[32:40], 1)                   // BackupLBA
	binary.LittleEndian.PutUint64(newBackupHeader[72:80], newBackupEntriesLBA) // PartitionEntryLBA
	binary.LittleEndian.PutUint32(newBackupHeader[16:20], 0)
	bCRC := crc32.ChecksumIEEE(newBackupHeader[:hdrSize])
	binary.LittleEndian.PutUint32(newBackupHeader[16:20], bCRC)

	return newPrimaryHeader, newBackupHeader, newEntries, newBackupEntriesLBA, newBackupHeaderLBA, targetIdx + 1, oldSectors, newSectors, nil
}
