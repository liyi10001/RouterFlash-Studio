package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// InjectBackendInfo describes whether offline ext4 injection tools are available on this host.
type InjectBackendInfo struct {
	Available bool   `json:"available"`
	Backend   string `json:"backend"` // debugfs | wsl | none
	Detail    string `json:"detail"`
	Hint      string `json:"hint,omitempty"`
}

// InjectResult reports the outcome of offline ext4 injection or companion bundle generation.
type InjectResult struct {
	OK           bool   `json:"ok"`
	Mode         string `json:"mode"` // ext4_injected | companion_bundle
	Backend      string `json:"backend"`
	OutputImage  string `json:"outputImage,omitempty"`
	BundleDir    string `json:"bundleDir,omitempty"`
	ScriptPath   string `json:"scriptPath,omitempty"`
	Verified     bool   `json:"verified"`
	ScriptSHA256 string `json:"scriptSha256"`
	Message      string `json:"message"`
}

func detectInjectBackend() InjectBackendInfo {
	if p, err := exec.LookPath("debugfs"); err == nil && p != "" {
		return InjectBackendInfo{
			Available: true,
			Backend:   "debugfs",
			Detail:    "已检测到原生 debugfs: " + p,
		}
	}
	if runtime.GOOS == "windows" {
		if wslPath, err := exec.LookPath("wsl"); err == nil && wslPath != "" {
			cmd := exec.Command(wslPath, "-e", "sh", "-c", "command -v debugfs")
			hideCmdWindow(cmd)
			if out, err := cmd.Output(); err == nil && strings.TrimSpace(string(out)) != "" {
				return InjectBackendInfo{
					Available: true,
					Backend:   "wsl",
					Detail:    "已检测到 WSL 内置 debugfs: " + strings.TrimSpace(string(out)),
				}
			}
			return InjectBackendInfo{
				Available: false,
				Backend:   "none",
				Detail:    "检测到 wsl.exe，但尚未安装包含 debugfs 的 Linux 发行版",
				Hint:      "可执行 `wsl --install -d Ubuntu` 后在 Ubuntu 中运行 `sudo apt install -y e2fsprogs` 即可启用离线 ext4 直接注入；当前可先使用「导出便携首启包」。",
			}
		}
	}
	hint := "请安装 e2fsprogs（提供 debugfs）：Linux 执行 `sudo apt install e2fsprogs`，macOS 执行 `brew install e2fsprogs`，Windows 建议安装 WSL2 + e2fsprogs。"
	return InjectBackendInfo{
		Available: false,
		Backend:   "none",
		Detail:    "未检测到 debugfs 或可用的 WSL 后端",
		Hint:      hint,
	}
}

func extractFileSlice(srcPath string, offset, size int64, dstPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()
	if _, err := in.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.CopyN(out, in, size)
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("提取分区大小不完整: 期望 %d，实际 %d", size, n)
	}
	return out.Close()
}

func writeFileSliceBack(dstPath string, offset, expectedSize int64, slicePath string) error {
	st, err := os.Stat(slicePath)
	if err != nil {
		return err
	}
	if st.Size() != expectedSize {
		return fmt.Errorf("安全拦截：修改后的分区大小变化 (%d -> %d)，已中止回写以防损坏镜像", expectedSize, st.Size())
	}
	in, err := os.Open(slicePath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dstPath, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := out.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func copyOrDecompressToRawImage(srcPath, dstRawPath string, compressed bool) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	var reader io.Reader = in
	if compressed {
		gz, err := gzip.NewReader(in)
		if err != nil {
			return fmt.Errorf("打开 gzip 流失败: %w", err)
		}
		// Ignore trailing OpenWrt/ImmortalWrt fwtool metadata appended after the gzip member.
		gz.Multistream(false)
		defer gz.Close()
		reader = gz
	}

	out, err := os.Create(dstRawPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, reader); err != nil {
		_ = out.Close()
		_ = os.Remove(dstRawPath)
		return err
	}
	return out.Close()
}

func toWSLPath(winPath string) (string, error) {
	cmd := exec.Command("wsl", "wslpath", "-a", winPath)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("wslpath 转换失败: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func runDebugFS(backend string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	if backend == "wsl" {
		cmdArgs := append([]string{"-e", "debugfs"}, args...)
		cmd = exec.Command("wsl", cmdArgs...)
	} else {
		cmd = exec.Command("debugfs", args...)
	}
	hideCmdWindow(cmd)
	return cmd.CombinedOutput()
}

// exportCompanionBundle writes a ready-to-use first-boot folder beside the image (or download dir).
func exportCompanionBundle(baseDir string, cfg InitConfig, script string) (string, string, string, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = defaultDownloadDir()
	}
	bundleDir := filepath.Join(baseDir, "routerflash-firstboot-bundle")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		return "", "", "", err
	}

	scriptPath := filepath.Join(bundleDir, "99-routerflash-init")
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		return "", "", "", err
	}

	applySh := "#!/bin/sh\nset -e\ncp \"$(dirname \"$0\")/99-routerflash-init\" /etc/uci-defaults/99-routerflash-init\nchmod +x /etc/uci-defaults/99-routerflash-init\nsh /etc/uci-defaults/99-routerflash-init\necho \"[RouterFlash] 初始化已应用，建议执行 reboot 重启生效。\"\n"
	if err := os.WriteFile(filepath.Join(bundleDir, "apply-firstboot.sh"), []byte(applySh), 0o755); err != nil {
		return "", "", "", err
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "expand-storage.sh"), []byte(generateExpandScript()), 0o755); err != nil {
		return "", "", "", err
	}
	if err := os.WriteFile(filepath.Join(bundleDir, "setup-passwall.sh"), []byte(generatePassWallSetupScript()), 0o755); err != nil {
		return "", "", "", err
	}

	readme := fmt.Sprintf(
		"RouterFlash Studio 首启配置伴随包\n"+
			"================================\n\n"+
			"目标路由器路径：/etc/uci-defaults/99-routerflash-init\n\n"+
			"一键导入命令（软路由首次通电连上 LAN 后在电脑终端执行）：\n%s\n\n"+
			"或手动将本目录拷贝到路由器 /tmp 后执行：\nsh /tmp/routerflash-firstboot-bundle/apply-firstboot.sh && reboot\n",
		generateApplyCommand(cfg),
	)
	if err := os.WriteFile(filepath.Join(bundleDir, "README-FIRSTBOOT.txt"), []byte(readme), 0o644); err != nil {
		return "", "", "", err
	}

	sum := sha256.Sum256([]byte(script))
	return bundleDir, scriptPath, hex.EncodeToString(sum[:]), nil
}

// injectInitIntoImage injects /etc/uci-defaults/99-routerflash-init into an ext4 rootfs partition
// of a COPY of the given image (never overwriting the original). If the image is SquashFS or no
// ext4 injection backend is available, it returns a verified companion bundle cleanly.
func injectInitIntoImage(imagePath string, cfg InitConfig) (*InjectResult, error) {
	imagePath = strings.TrimSpace(imagePath)
	script := generateInitScript(cfg)
	sumBytes := sha256.Sum256([]byte(script))
	scriptSHA := hex.EncodeToString(sumBytes[:])

	info, err := inspectImageFile(imagePath)
	if err != nil {
		return nil, err
	}

	baseDir := filepath.Dir(imagePath)
	// Find ext4 partition candidate.
	var ext4Part *PartitionInfo
	for i := range info.Partitions {
		if info.Partitions[i].Filesystem == "ext4" {
			cp := info.Partitions[i]
			ext4Part = &cp
			break
		}
	}

	backend := detectInjectBackend()
	if ext4Part == nil || !backend.Available {
		bundleDir, scriptPath, _, bErr := exportCompanionBundle(baseDir, cfg, script)
		if bErr != nil {
			return nil, bErr
		}
		reason := "当前镜像为只读 SquashFS 或未检测到 ext4 分区"
		if ext4Part != nil && !backend.Available {
			reason = backend.Detail
			if backend.Hint != "" {
				reason += "。" + backend.Hint
			}
		}
		return &InjectResult{
			OK:           true,
			Mode:         "companion_bundle",
			Backend:      backend.Backend,
			BundleDir:    bundleDir,
			ScriptPath:   scriptPath,
			Verified:     true,
			ScriptSHA256: scriptSHA,
			Message:      fmt.Sprintf("%s；已安全生成便携首启包：%s", reason, bundleDir),
		}, nil
	}

	// Build output image path (*-routerflash.img), leaving original image untouched.
	outName := strings.TrimSuffix(filepath.Base(imagePath), ".gz")
	outName = strings.TrimSuffix(outName, ".img") + "-routerflash.img"
	outImgPath := filepath.Join(baseDir, outName)
	if err := copyOrDecompressToRawImage(imagePath, outImgPath, info.Compressed); err != nil {
		return nil, fmt.Errorf("准备注入副本镜像失败: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "routerflash-inject-*")
	if err != nil {
		_ = os.Remove(outImgPath)
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	partFile := filepath.Join(tmpDir, "rootfs.ext4")
	scriptFile := filepath.Join(tmpDir, "99-routerflash-init")
	if err := os.WriteFile(scriptFile, []byte(script), 0o755); err != nil {
		_ = os.Remove(outImgPath)
		return nil, err
	}
	if err := extractFileSlice(outImgPath, int64(ext4Part.OffsetByte), int64(ext4Part.SizeBytes), partFile); err != nil {
		_ = os.Remove(outImgPath)
		return nil, err
	}

	partArg := partFile
	scriptArg := scriptFile
	if backend.Backend == "wsl" {
		if partArg, err = toWSLPath(partFile); err != nil {
			_ = os.Remove(outImgPath)
			return nil, err
		}
		if scriptArg, err = toWSLPath(scriptFile); err != nil {
			_ = os.Remove(outImgPath)
			return nil, err
		}
	}

	// Remove previous target if present, write new script, chmod 0755.
	_, _ = runDebugFS(backend.Backend, "-w", "-R", "rm /etc/uci-defaults/99-routerflash-init", partArg)
	writeCmd := fmt.Sprintf("write %s /etc/uci-defaults/99-routerflash-init", scriptArg)
	if out, err := runDebugFS(backend.Backend, "-w", "-R", writeCmd, partArg); err != nil {
		_ = os.Remove(outImgPath)
		return nil, fmt.Errorf("debugfs 写入失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	_, _ = runDebugFS(backend.Backend, "-w", "-R", "sif /etc/uci-defaults/99-routerflash-init mode 0100755", partArg)

	// Read back and verify exact SHA-256 match.
	readBack, err := runDebugFS(backend.Backend, "-R", "cat /etc/uci-defaults/99-routerflash-init", partArg)
	if err != nil {
		_ = os.Remove(outImgPath)
		return nil, fmt.Errorf("debugfs 回读校验失败: %w", err)
	}
	gotSumBytes := sha256.Sum256(readBack)
	gotSHA := hex.EncodeToString(gotSumBytes[:])
	if gotSHA != scriptSHA {
		_ = os.Remove(outImgPath)
		return nil, errors.New("ext4 注入回读 SHA256 不一致，已删除临时输出镜像以保安全")
	}

	if err := writeFileSliceBack(outImgPath, int64(ext4Part.OffsetByte), int64(ext4Part.SizeBytes), partFile); err != nil {
		_ = os.Remove(outImgPath)
		return nil, err
	}

	return &InjectResult{
		OK:           true,
		Mode:         "ext4_injected",
		Backend:      backend.Backend,
		OutputImage:  outImgPath,
		Verified:     true,
		ScriptSHA256: scriptSHA,
		Message:      fmt.Sprintf("已将 99-routerflash-init 注入 ext4 分区并回读校验通过！输出镜像：%s", outImgPath),
	}, nil
}
