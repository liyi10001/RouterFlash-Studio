package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestComputeMBRPartition2Expansion(t *testing.T) {
	img := buildSyntheticMBRImage("squashfs")
	mbr := img[:512]
	// Set deterministic disk signature to verify PARTUUID preservation.
	copy(mbr[440:444], []byte{0x12, 0x34, 0x56, 0x78})

	diskBytes := int64(4 * 1024 * 1024 * 1024) // 4 GiB card
	out, partIdx, oldSec, newSec, err := computeMBRPartition2Expansion(mbr, diskBytes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if partIdx != 1 {
		t.Fatalf("expected partition 1, got %d", partIdx)
	}
	if !bytes.Equal(out[440:444], []byte{0x12, 0x34, 0x56, 0x78}) {
		t.Fatal("MBR disk signature changed; PARTUUID would break!")
	}
	if oldSec != 2048 || newSec <= oldSec {
		t.Fatalf("expected sectors to grow from %d, got %d", oldSec, newSec)
	}
	wantNew := uint64(diskBytes/512) - 2048 - 2048
	if newSec != wantNew {
		t.Fatalf("expected newSectors=%d, got %d", wantNew, newSec)
	}
	gotStart := binary.LittleEndian.Uint32(out[446+8 : 446+12])
	if gotStart != 2048 {
		t.Fatalf("startLBA must stay 2048, got %d", gotStart)
	}
}

func TestComputeGPTExpansionAndCRCs(t *testing.T) {
	primary := make([]byte, 512)
	copy(primary[0:8], []byte("EFI PART"))
	binary.LittleEndian.PutUint32(primary[12:16], 92)
	binary.LittleEndian.PutUint64(primary[24:32], 1)
	binary.LittleEndian.PutUint64(primary[32:40], 4095)
	binary.LittleEndian.PutUint64(primary[40:48], 34)
	binary.LittleEndian.PutUint64(primary[48:56], 4062)
	copy(primary[56:72], []byte("DISK-GUID-123456"))
	binary.LittleEndian.PutUint64(primary[72:80], 2)
	binary.LittleEndian.PutUint32(primary[80:84], 4)
	binary.LittleEndian.PutUint32(primary[84:88], 128)

	entries := make([]byte, 4*128)
	// Partition 1: EFI System (2048..4095)
	efiGUID := []byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}
	copy(entries[0:16], efiGUID)
	binary.LittleEndian.PutUint64(entries[32:40], 2048)
	binary.LittleEndian.PutUint64(entries[40:48], 4095)
	// Partition 2: Linux Filesystem (4096..6143)
	linuxGUID := []byte{0xAF, 0x3D, 0xC6, 0x0F, 0x83, 0x84, 0x72, 0x47, 0x8E, 0x79, 0x3D, 0x69, 0xD8, 0x47, 0x7D, 0xE4}
	copy(entries[128:144], linuxGUID)
	copy(entries[144:160], []byte("PART-GUID-654321"))
	binary.LittleEndian.PutUint64(entries[128+32:128+40], 4096)
	binary.LittleEndian.PutUint64(entries[128+40:128+48], 6143)

	diskBytes := int64(32 * 1024 * 1024 * 1024) // 32 GiB card
	newP, newB, newE, backupEntLBA, backupHdrLBA, pIdx, oldSec, newSec, err := computeGPTExpansion(primary, entries, diskBytes)
	if err != nil {
		t.Fatalf("computeGPTExpansion failed: %v", err)
	}
	if pIdx != 2 || oldSec != 2048 || newSec <= 60_000_000 {
		t.Fatalf("unexpected GPT growth: idx=%d old=%d new=%d", pIdx, oldSec, newSec)
	}
	if !bytes.Equal(newP[56:72], []byte("DISK-GUID-123456")) || !bytes.Equal(newE[144:160], []byte("PART-GUID-654321")) {
		t.Fatal("GPT GUIDs changed; PARTUUID would break!")
	}
	if backupHdrLBA != uint64(diskBytes/512)-1 || backupEntLBA >= backupHdrLBA {
		t.Fatalf("unexpected backup LBAs: ent=%d hdr=%d", backupEntLBA, backupHdrLBA)
	}
	// Verify primary header CRC32.
	storedCRC := binary.LittleEndian.Uint32(newP[16:20])
	chk := make([]byte, 92)
	copy(chk, newP[:92])
	binary.LittleEndian.PutUint32(chk[16:20], 0)
	if crc32.ChecksumIEEE(chk) != storedCRC {
		t.Fatal("primary GPT header CRC32 mismatch")
	}
	// Verify backup header CRC32.
	storedBCRC := binary.LittleEndian.Uint32(newB[16:20])
	chkb := make([]byte, 92)
	copy(chkb, newB[:92])
	binary.LittleEndian.PutUint32(chkb[16:20], 0)
	if crc32.ChecksumIEEE(chkb) != storedBCRC {
		t.Fatal("backup GPT header CRC32 mismatch")
	}
	// Verify entries CRC32.
	if binary.LittleEndian.Uint32(newP[88:92]) != crc32.ChecksumIEEE(newE) {
		t.Fatal("GPT entries CRC32 mismatch")
	}
}
