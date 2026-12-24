//go:build windows

package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	winGenericRead         = 0x80000000
	winGenericWrite        = 0x40000000
	winFileShareRead       = 0x00000001
	winFileShareWrite      = 0x00000002
	winOpenExisting        = 3
	fsctlLockVolume        = 0x00090018
	fsctlUnlockVolume      = 0x0009001C
	fsctlDismountVolume    = 0x00090020
	ioctlDiskUpdateProps   = 0x00070140
	ioctlStorageEjectMedia = 0x002D4808
	writeChunkSize         = 4 * 1024 * 1024 // 4 MiB sector-aligned streaming buffer
	verifySampleSize       = 1 * 1024 * 1024 // Verify first 1 MiB readback SHA-256
)

var (
	modShell32          = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdmin   = modShell32.NewProc("IsUserAnAdmin")
	procShellExecuteW   = modShell32.NewProc("ShellExecuteW")
	modKernel32         = syscall.NewLazyDLL("kernel32.dll")
	procSetFilePtrEx    = modKernel32.NewProc("SetFilePointerEx")
	procFlushFileBuffer = modKernel32.NewProc("FlushFileBuffers")
)

func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func isAdmin() bool {
	r, _, _ := procIsUserAnAdmin.Call()
	return r != 0
}

func relaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	argsList := make([]string, 0, len(os.Args))
	hasRestartFlag := false
	for _, a := range os.Args[1:] {
		if a == "--elevated-restart" || a == "-elevated-restart" {
			hasRestartFlag = true
		}
		argsList = append(argsList, a)
	}
	if !hasRestartFlag {
		argsList = append(argsList, "--elevated-restart")
	}
	args := strings.Join(argsList, " ")
	var argsPtr *uint16
	if args != "" {
		argsPtr, err = syscall.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	// SW_SHOWNORMAL = 1
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(argsPtr)),
		0,
		1,
	)
	if ret <= 32 {
		return fmt.Errorf("UAC 提权启动失败 (code %d): %v", ret, callErr)
	}
	return nil
}

func openDevice(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	return syscall.CreateFile(
		p,
		access,
		winFileShareRead|winFileShareWrite,
		nil,
		winOpenExisting,
		0,
		0,
	)
}

func ioctlNoData(h syscall.Handle, code uint32) error {
	var returned uint32
	return syscall.DeviceIoControl(h, code, nil, 0, nil, 0, &returned, nil)
}

func seekStart(h syscall.Handle) error {
	var newPos int64
	r, _, err := procSetFilePtrEx.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&newPos)), 0)
	if r == 0 {
		return err
	}
	return nil
}

func writeAllAligned(h syscall.Handle, data []byte) error {
	if rem := len(data) % 512; rem != 0 {
		pad := make([]byte, 512-rem)
		data = append(data, pad...)
	}
	var offset int
	for offset < len(data) {
		var written uint32
		if err := syscall.WriteFile(h, data[offset:], &written, nil); err != nil {
			return err
		}
		if written == 0 {
			return errors.New("WriteFile 返回 0 字节")
		}
		offset += int(written)
	}
	return nil
}

func lockAndDismountVolumes(letters []string, m *flashManager) []syscall.Handle {
	handles := make([]syscall.Handle, 0, len(letters))
	for _, letter := range letters {
		l := strings.TrimSpace(strings.TrimSuffix(letter, ":"))
		if l == "" {
			continue
		}
		volPath := `\\.\` + l + `:`
		h, err := openDevice(volPath, winGenericRead|winGenericWrite)
		if err != nil {
			m.addLog(fmt.Sprintf("提示: 打开卷 %s 跳过 (%v)", volPath, err))
			continue
		}
		_ = ioctlNoData(h, fsctlLockVolume)
		if err := ioctlNoData(h, fsctlDismountVolume); err != nil {
			m.addLog(fmt.Sprintf("提示: 卸载卷 %s 返回: %v", volPath, err))
		} else {
			m.addLog(fmt.Sprintf("已锁定并卸载卷 %s", volPath))
		}
		handles = append(handles, h)
	}
	return handles
}

func releaseVolumes(handles []syscall.Handle) {
	for _, h := range handles {
		_ = ioctlNoData(h, fsctlUnlockVolume)
		_ = syscall.CloseHandle(h)
	}
}

func seekOffset(h syscall.Handle, off int64) error {
	var newPos int64
	r, _, err := procSetFilePtrEx.Call(uintptr(h), uintptr(off), uintptr(unsafe.Pointer(&newPos)), 0)
	if r == 0 {
		return err
	}
	return nil
}

func readExactOffset(h syscall.Handle, off int64, buf []byte) error {
	if err := seekOffset(h, off); err != nil {
		return err
	}
	var got int
	for got < len(buf) {
		var nr uint32
		if err := syscall.ReadFile(h, buf[got:], &nr, nil); err != nil {
			return err
		}
		if nr == 0 {
			return errors.New("读取磁盘提前遇到 EOF")
		}
		got += int(nr)
	}
	return nil
}

func writeExactOffset(h syscall.Handle, off int64, data []byte) error {
	if err := seekOffset(h, off); err != nil {
		return err
	}
	return writeAllAligned(h, data)
}

func applyAutoExpandOnHandle(h syscall.Handle, info *ImageInfo, diskBytes int64, m *flashManager) error {
	switch info.PartitionTable {
	case "MBR":
		mbr := make([]byte, 512)
		if err := readExactOffset(h, 0, mbr); err != nil {
			return err
		}
		newMBR, partIdx, oldSec, newSec, err := computeMBRPartition2Expansion(mbr, diskBytes)
		if err != nil {
			return err
		}
		if newMBR == nil {
			m.addLog(fmt.Sprintf("自动扩盘跳过：#%d 分区已充分利用磁盘空间", partIdx))
			return nil
		}
		if err := writeExactOffset(h, 0, newMBR); err != nil {
			return err
		}
		_, _, _ = procFlushFileBuffer.Call(uintptr(h))
		check := make([]byte, 512)
		if err := readExactOffset(h, 0, check); err != nil {
			return err
		}
		if !bytes.Equal(check, newMBR) {
			return errors.New("MBR 扩容回读校验不一致")
		}
		m.addLog(fmt.Sprintf("🎉 自动扩盘成功：MBR 分区 #%d 已从 %s 拉满至 %s（PARTUUID 不变）！",
			partIdx, formatBytes(int64(oldSec*512)), formatBytes(int64(newSec*512))))
		if info.RootFS == "squashfs" {
			m.addLog("SquashFS 首次通电启动时，系统将自动把扩出来的全部空间初始化为大容量 overlay！")
		} else {
			m.addLog("ext4 镜像首次开机后运行 resize2fs 或 /root/expand-storage.sh --apply 即可拉伸文件系统。")
		}
		return nil

	case "GPT":
		hdr := make([]byte, 512)
		if err := readExactOffset(h, 512, hdr); err != nil {
			return err
		}
		entryLBA := binary.LittleEndian.Uint64(hdr[72:80])
		numEntries := binary.LittleEndian.Uint32(hdr[80:84])
		entrySize := binary.LittleEndian.Uint32(hdr[84:88])
		entriesLen := int(numEntries * entrySize)
		if entriesLen <= 0 || entriesLen > 1024*1024 {
			return errors.New("GPT 分区表大小异常，已跳过自动扩盘")
		}
		entries := make([]byte, entriesLen)
		if err := readExactOffset(h, int64(entryLBA*512), entries); err != nil {
			return err
		}
		newP, newB, newE, backupEntLBA, backupHdrLBA, pIdx, oldSec, newSec, err := computeGPTExpansion(hdr, entries, diskBytes)
		if err != nil {
			return err
		}
		if newP == nil {
			m.addLog(fmt.Sprintf("自动扩盘跳过：GPT 分区 #%d 已充分利用磁盘空间", pIdx))
			return nil
		}
		// Write backup first, then primary for crash safety.
		if err := writeExactOffset(h, int64(backupEntLBA*512), newE); err != nil {
			return err
		}
		if err := writeExactOffset(h, int64(backupHdrLBA*512), newB); err != nil {
			return err
		}
		if err := writeExactOffset(h, int64(entryLBA*512), newE); err != nil {
			return err
		}
		if err := writeExactOffset(h, 512, newP); err != nil {
			return err
		}
		_, _, _ = procFlushFileBuffer.Call(uintptr(h))
		check := make([]byte, 512)
		if err := readExactOffset(h, 512, check); err != nil {
			return err
		}
		if !bytes.Equal(check, newP) {
			return errors.New("GPT 扩容回读校验不一致")
		}
		m.addLog(fmt.Sprintf("🎉 自动扩盘成功：GPT 分区 #%d 已从 %s 拉满至 %s（已重算 CRC32 并迁移备份表）！",
			pIdx, formatBytes(int64(oldSec*512)), formatBytes(int64(newSec*512))))
		return nil
	default:
		m.addLog("提示：未识别 GPT/MBR 分区表，已跳过自动扩盘。")
		return nil
	}
}

func writeImageToPhysicalDisk(ctx context.Context, imagePath string, info *ImageInfo, diskPath string, fullVerify, autoExpandDisk bool, m *flashManager) (bool, error) {
	if !isAdmin() {
		return false, errors.New("需要管理员权限才能写入物理磁盘")
	}

	// Re-verify disk safety right before touching raw device.
	disk, err := verifyWindowsDiskSafe(diskPath)
	if err != nil {
		return false, err
	}
	if info.UncompressedBytes <= 0 {
		return false, errors.New("镜像解压后大小无效")
	}
	if info.UncompressedBytes > disk.SizeBytes {
		return false, fmt.Errorf("镜像大小 (%s) 大于目标磁盘容量 (%s)", info.UncompressedHuman, disk.SizeHuman)
	}
	m.addLog(fmt.Sprintf("二次安全校验通过: #%d %s (%s / %s)", disk.Number, disk.Name, disk.SizeHuman, disk.BusType))

	volHandles := lockAndDismountVolumes(disk.DriveLetters, m)
	defer releaseVolumes(volHandles)

	diskHandle, err := openDevice(disk.Path, winGenericRead|winGenericWrite)
	if err != nil {
		return false, fmt.Errorf("打开物理磁盘 %s 失败（请确认没有其他程序占用该盘）: %w", disk.Path, err)
	}
	defer func() {
		_ = ioctlNoData(diskHandle, ioctlDiskUpdateProps)
		_ = syscall.CloseHandle(diskHandle)
	}()

	srcFile, err := os.Open(imagePath)
	if err != nil {
		return false, err
	}
	defer srcFile.Close()

	var reader io.Reader = srcFile
	if info.Compressed {
		gz, err := gzip.NewReader(srcFile)
		if err != nil {
			return false, fmt.Errorf("解压 gzip 流失败: %w", err)
		}
		// Ignore trailing OpenWrt/ImmortalWrt fwtool metadata appended after the gzip member.
		gz.Multistream(false)
		defer gz.Close()
		reader = gz
		m.addLog("已开启边解压边写入模式（零额外临时磁盘写入）。")
	}

	m.update(func(s *FlashStatus) { s.Stage = "正在写入镜像" })
	buf := make([]byte, writeChunkSize)
	sampleHash := sha256.New()
	fullHash := sha256.New()
	var sampleCaptured int64
	var writtenTotal int64
	startTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			return false, context.Canceled
		default:
		}

		n, readErr := io.ReadFull(reader, buf)
		if n > 0 {
			chunk := buf[:n]
			if fullVerify {
				_, _ = fullHash.Write(chunk)
			}
			if sampleCaptured < verifySampleSize {
				need := int64(verifySampleSize) - sampleCaptured
				if int64(len(chunk)) < need {
					need = int64(len(chunk))
				}
				_, _ = sampleHash.Write(chunk[:need])
				sampleCaptured += need
			}

			if err := writeAllAligned(diskHandle, chunk); err != nil {
				return false, fmt.Errorf("写入偏移 %d 处失败: %w", writtenTotal, err)
			}
			writtenTotal += int64(n)
			elapsed := time.Since(startTime).Seconds()
			speed := 0.0
			eta := 0
			if elapsed > 0.1 {
				speed = (float64(writtenTotal) / 1048576.0) / elapsed
				if speed > 0.1 && info.UncompressedBytes > writtenTotal {
					eta = int((float64(info.UncompressedBytes-writtenTotal) / 1048576.0) / speed)
				}
			}
			pct := int((writtenTotal * 100) / info.UncompressedBytes)
			if pct > 99 {
				pct = 99
			}
			m.update(func(s *FlashStatus) {
				s.WrittenBytes = writtenTotal
				s.Percent = pct
				s.SpeedMBps = speed
				s.ETASec = eta
			})
		}

		if readErr == io.EOF || errors.Is(readErr, io.ErrUnexpectedEOF) {
			break
		}
		if readErr != nil {
			return false, fmt.Errorf("读取源镜像失败: %w", readErr)
		}
	}

	m.addLog("正在刷新磁盘写缓存 (FlushFileBuffers)...")
	if r, _, err := procFlushFileBuffer.Call(uintptr(diskHandle)); r == 0 {
		m.addLog(fmt.Sprintf("提示: FlushFileBuffers 返回: %v", err))
	}

	// Read back either the entire written image or the first 1 MiB to verify data landed intact.
	if fullVerify {
		m.update(func(s *FlashStatus) { s.Stage = "全量回读校验中"; s.State = "verifying"; s.Percent = 0 })
		if err := seekStart(diskHandle); err != nil {
			return false, fmt.Errorf("回读定位失败: %w", err)
		}
		readHash := sha256.New()
		vbuf := make([]byte, writeChunkSize)
		var verifiedBytes int64
		for verifiedBytes < writtenTotal {
			select {
			case <-ctx.Done():
				return false, context.Canceled
			default:
			}
			want := int64(len(vbuf))
			remain := writtenTotal - verifiedBytes
			if remain < want {
				want = remain
			}
			alignedWant := want
			if rem := alignedWant % 512; rem != 0 {
				alignedWant += 512 - rem
			}
			var got int
			for int64(got) < alignedWant {
				var nr uint32
				if err := syscall.ReadFile(diskHandle, vbuf[got:alignedWant], &nr, nil); err != nil {
					return false, fmt.Errorf("全量回读校验失败 (偏移 %d): %w", verifiedBytes, err)
				}
				if nr == 0 {
					return false, errors.New("全量回读校验提前遇到磁盘末尾")
				}
				got += int(nr)
			}
			_, _ = readHash.Write(vbuf[:want])
			verifiedBytes += want
			pct := int((verifiedBytes * 100) / writtenTotal)
			m.update(func(s *FlashStatus) { s.Percent = pct })
		}
		expectedFull := hex.EncodeToString(fullHash.Sum(nil))
		actualFull := hex.EncodeToString(readHash.Sum(nil))
		if !bytes.Equal([]byte(expectedFull), []byte(actualFull)) {
			return false, fmt.Errorf("全量回读校验不匹配：期望 %s，实际 %s", expectedFull[:16], actualFull[:16])
		}
		m.addLog(fmt.Sprintf("全量 %s 回读 SHA256 校验通过 (%s)", formatBytes(writtenTotal), actualFull[:16]))
		if autoExpandDisk {
			m.update(func(s *FlashStatus) { s.Stage = "自动扩满根分区中" })
			if err := applyAutoExpandOnHandle(diskHandle, info, disk.SizeBytes, m); err != nil {
				m.addLog("提示：自动扩盘未执行 (" + err.Error() + ")，镜像本身已校验通过，可开机后用 expand-storage.sh 扩容。")
			}
		}
		return true, nil
	}

	m.update(func(s *FlashStatus) { s.Stage = "头部回读校验中"; s.State = "verifying" })
	if err := seekStart(diskHandle); err != nil {
		return false, fmt.Errorf("回读定位失败: %w", err)
	}
	verifyLen := int(sampleCaptured)
	if verifyLen%512 != 0 {
		verifyLen += 512 - (verifyLen % 512)
	}
	rbuf := make([]byte, verifyLen)
	var readGot int
	for readGot < verifyLen {
		var nr uint32
		if err := syscall.ReadFile(diskHandle, rbuf[readGot:], &nr, nil); err != nil {
			return false, fmt.Errorf("回读校验失败: %w", err)
		}
		if nr == 0 {
			break
		}
		readGot += int(nr)
	}
	if int64(readGot) < sampleCaptured {
		return false, errors.New("回读校验数据长度不足")
	}
	expectedHead := hex.EncodeToString(sampleHash.Sum(nil))
	actualHeadSum := sha256.Sum256(rbuf[:sampleCaptured])
	actualHead := hex.EncodeToString(actualHeadSum[:])
	if !bytes.Equal([]byte(expectedHead), []byte(actualHead)) {
		return false, fmt.Errorf("回读校验不匹配：期望头部 SHA256 %s，实际 %s", expectedHead[:12], actualHead[:12])
	}
	m.addLog(fmt.Sprintf("头部 %s 回读 SHA256 校验通过 (%s)", formatBytes(sampleCaptured), actualHead[:12]))
	if autoExpandDisk {
		m.update(func(s *FlashStatus) { s.Stage = "自动扩满根分区中" })
		if err := applyAutoExpandOnHandle(diskHandle, info, disk.SizeBytes, m); err != nil {
			m.addLog("提示：自动扩盘未执行 (" + err.Error() + ")，镜像本身已校验通过，可开机后用 expand-storage.sh 扩容。")
		}
	}
	return true, nil
}

func ejectPhysicalDisk(diskPath string) error {
	disk, err := verifyWindowsDiskSafe(diskPath)
	if err != nil {
		return err
	}
	var lastErr error
	ejected := false
	for _, letter := range disk.DriveLetters {
		l := strings.TrimSpace(strings.TrimSuffix(letter, ":"))
		if l == "" {
			continue
		}
		h, err := openDevice(`\\.\`+l+`:`, winGenericRead|winGenericWrite)
		if err != nil {
			lastErr = err
			continue
		}
		_ = ioctlNoData(h, fsctlLockVolume)
		_ = ioctlNoData(h, fsctlDismountVolume)
		if err := ioctlNoData(h, ioctlStorageEjectMedia); err == nil {
			ejected = true
		} else {
			lastErr = err
		}
		_ = syscall.CloseHandle(h)
	}
	if ejected {
		return nil
	}
	// Fallback: send eject directly to PhysicalDrive handle.
	h, err := openDevice(disk.Path, winGenericRead)
	if err != nil {
		if lastErr != nil {
			return lastErr
		}
		return err
	}
	defer syscall.CloseHandle(h)
	if err := ioctlNoData(h, ioctlStorageEjectMedia); err != nil {
		if lastErr != nil {
			return lastErr
		}
		return err
	}
	return nil
}
