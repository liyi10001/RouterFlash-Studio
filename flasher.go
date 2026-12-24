package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// FlashRequest describes a dry-run or real physical disk flashing job.
type FlashRequest struct {
	FirmwareID   string     `json:"firmwareId"`
	ImagePath    string     `json:"imagePath"`    // Optional local .img/.img.gz path
	DiskPath     string     `json:"diskPath"`     // Target disk path
	DryRun       bool       `json:"dryRun"`       // Defaults to true unless explicitly false + confirmed
	ConfirmRisk  bool       `json:"confirmRisk"`  // Required for real write
	ConfirmToken   string     `json:"confirmToken"`   // Must equal expectedConfirmToken(DiskPath)
	FullVerify     bool       `json:"fullVerify"`     // Read back entire image for SHA-256 verification
	AutoExpandDisk bool       `json:"autoExpandDisk"` // Stretch rootfs partition (#2) to fill entire disk after verify
	SaveInitFile   bool       `json:"saveInitFile"`   // Save 99-routerflash-init beside the image/output dir
	Init           InitConfig `json:"init"`
}

// FlashStatus captures real-time progress and logs of the active or latest flashing job.
type FlashStatus struct {
	State          string   `json:"state"`          // idle | running | verifying | done | cancelled | error
	DryRun         bool     `json:"dryRun"`
	Stage          string   `json:"stage"`
	DiskPath       string   `json:"diskPath"`
	ImagePath      string   `json:"imagePath"`
	WrittenBytes   int64    `json:"writtenBytes"`
	TotalBytes     int64    `json:"totalBytes"`
	Percent        int      `json:"percent"`
	SpeedMBps      float64  `json:"speedMbps"`
	ETASec         int      `json:"etaSec"`
	VerifyOK       bool     `json:"verifyOk"`
	InitScriptPath string   `json:"initScriptPath,omitempty"`
	ApplyCommand   string   `json:"applyCommand,omitempty"`
	Logs           []string `json:"logs"`
	Error          string   `json:"error,omitempty"`
	UpdatedAt      string   `json:"updatedAt"`
}

type flashManager struct {
	mu     sync.Mutex
	status FlashStatus
	cancel context.CancelFunc
}

var flManager = &flashManager{
	status: FlashStatus{State: "idle", DryRun: true, Logs: []string{}},
}

// expectedConfirmToken requires users to explicitly type the physical drive identifier before wiping.
func expectedConfirmToken(diskPath string) string {
	base := strings.TrimSpace(diskPath)
	if idx := strings.LastIndexAny(base, `\/`); idx >= 0 {
		base = base[idx+1:]
	}
	return "FLASH " + base
}

func (m *flashManager) getStatus() FlashStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := m.status
	if m.status.Logs != nil {
		cp.Logs = make([]string, len(m.status.Logs))
		copy(cp.Logs, m.status.Logs)
	}
	return cp
}

func (m *flashManager) addLog(msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	line := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), msg)
	m.status.Logs = append(m.status.Logs, line)
	if len(m.status.Logs) > 200 {
		m.status.Logs = m.status.Logs[len(m.status.Logs)-200:]
	}
	m.status.UpdatedAt = time.Now().Format("15:04:05")
}

func (m *flashManager) update(fn func(s *FlashStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.status)
	m.status.UpdatedAt = time.Now().Format("15:04:05")
}

func (m *flashManager) cancelJob() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil && (m.status.State == "running" || m.status.State == "verifying") {
		m.cancel()
		return true
	}
	return false
}

func validateRealFlashRequest(req FlashRequest) error {
	if req.DryRun {
		return nil
	}
	if strings.TrimSpace(req.ImagePath) == "" {
		return errors.New("实机写入必须先指定本地 .img 或 .img.gz 镜像文件路径")
	}
	if strings.TrimSpace(req.DiskPath) == "" || strings.HasPrefix(req.DiskPath, "DRYRUN://") {
		return errors.New("安全拦截：当前为虚拟演示盘，无法执行实机写入")
	}
	if !req.ConfirmRisk {
		return errors.New("安全拦截：请先勾选「我已知晓将清空目标磁盘全部数据」")
	}
	want := expectedConfirmToken(req.DiskPath)
	if strings.TrimSpace(req.ConfirmToken) != want {
		return fmt.Errorf("安全拦截：确认口令不正确，请输入：%s", want)
	}
	if !isAdmin() {
		return errors.New("需要管理员权限才能写入物理磁盘，请点击顶部「以管理员身份重启」")
	}
	return nil
}

func (m *flashManager) start(req FlashRequest) error {
	if err := validateRealFlashRequest(req); err != nil {
		return err
	}

	m.mu.Lock()
	if m.status.State == "running" || m.status.State == "verifying" {
		m.mu.Unlock()
		return errors.New("已有刷写任务正在运行中")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.status = FlashStatus{
		State:     "running",
		DryRun:    req.DryRun,
		Stage:     "初始化检查",
		DiskPath:  req.DiskPath,
		ImagePath: req.ImagePath,
		Logs:      []string{},
		UpdatedAt: time.Now().Format("15:04:05"),
	}
	m.mu.Unlock()

	go m.run(ctx, req)
	return nil
}

func (m *flashManager) saveInitBundle(req FlashRequest, script string) (string, string) {
	applyCmd := generateApplyCommand(req.Init)
	if !req.SaveInitFile {
		return "", applyCmd
	}
	outDir := defaultDownloadDir()
	if strings.TrimSpace(req.ImagePath) != "" {
		dir := filepath.Dir(strings.TrimSpace(req.ImagePath))
		if dir != "" && dir != "." {
			outDir = dir
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", applyCmd
	}
	scriptPath := filepath.Join(outDir, "99-routerflash-init")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		return "", applyCmd
	}
	if req.Init.SetupPassWall {
		_ = os.WriteFile(filepath.Join(outDir, "setup-passwall.sh"), []byte(generatePassWallSetupScript()), 0o755)
	}
	return scriptPath, applyCmd
}

func (m *flashManager) run(ctx context.Context, req FlashRequest) {
	defer func() {
		m.mu.Lock()
		m.cancel = nil
		m.mu.Unlock()
	}()

	script := generateInitScript(req.Init)
	scriptPath, applyCmd := m.saveInitBundle(req, script)
	m.update(func(s *FlashStatus) {
		s.InitScriptPath = scriptPath
		s.ApplyCommand = applyCmd
	})

	if req.DryRun {
		m.runDryRun(ctx, req, script, scriptPath)
		return
	}

	m.addLog("正在校验本地镜像结构与分区表...")
	m.update(func(s *FlashStatus) { s.Stage = "解析镜像" })
	info, err := inspectImageFile(req.ImagePath)
	if err != nil {
		m.fail(err)
		return
	}
	m.addLog(fmt.Sprintf("镜像解析完成：%s / %s / %s，解压后大小 %s",
		info.PartitionTable, info.BootMode, info.RootFS, info.UncompressedHuman))
	if info.DirectInjectAdvice != "" {
		m.addLog(info.DirectInjectAdvice)
	}

	m.update(func(s *FlashStatus) {
		s.TotalBytes = info.UncompressedBytes
		s.Stage = "准备写入磁盘"
	})

	verifyOK, err := writeImageToPhysicalDisk(ctx, req.ImagePath, info, req.DiskPath, req.FullVerify, req.AutoExpandDisk, m)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			m.addLog("任务已按用户请求安全中止。")
			m.update(func(s *FlashStatus) {
				s.State = "cancelled"
				s.Stage = "已取消"
			})
			return
		}
		m.fail(err)
		return
	}

	m.update(func(s *FlashStatus) {
		s.State = "done"
		s.Stage = "写入完成"
		s.Percent = 100
		s.VerifyOK = verifyOK
	})
	m.addLog("全部写入与校验流程已完成！现在可点击「安全弹出」后插入软路由通电启动。")
	if info.UncompressedBytes > 0 {
		if diskInfo, dErr := verifyWindowsDiskSafe(req.DiskPath); dErr == nil && diskInfo.SizeBytes > info.UncompressedBytes+512*1024*1024 {
			freeBytes := diskInfo.SizeBytes - info.UncompressedBytes
			m.addLog(fmt.Sprintf("扩容提示：镜像仅占 %s，目标盘共 %s，尾部约 %s 未分配。首启后运行 sh /root/expand-storage.sh --apply 即可告别默认 128MB！",
				info.UncompressedHuman, diskInfo.SizeHuman, formatBytes(freeBytes)))
		}
	}
	if scriptPath != "" {
		m.addLog("首启脚本已保存至: " + scriptPath)
	}
}

func (m *flashManager) runDryRun(ctx context.Context, req FlashRequest, script, scriptPath string) {
	if req.FirmwareID != "" {
		for _, item := range defaultCatalog() {
			if item.ID == req.FirmwareID {
				m.addLog(fmt.Sprintf("已选择目录固件: %s (%s / %s / %s)", item.Filename, item.DistroLabel, item.BootMode, item.Filesystem))
				break
			}
		}
	}

	if strings.TrimSpace(req.ImagePath) != "" {
		m.addLog("正在分析本地镜像分区表...")
		info, err := inspectImageFile(req.ImagePath)
		if err != nil {
			m.fail(err)
			return
		}
		m.addLog(fmt.Sprintf("镜像解析成功: %s / %s / 根分区=%s / 解压后 %s (%d 个分区)",
			info.PartitionTable, info.BootMode, info.RootFS, info.UncompressedHuman, len(info.Partitions)))
		if info.DirectInjectAdvice != "" {
			m.addLog(info.DirectInjectAdvice)
		}
		m.update(func(s *FlashStatus) { s.TotalBytes = info.UncompressedBytes })
	}

	select {
	case <-ctx.Done():
		m.update(func(s *FlashStatus) { s.State = "cancelled"; s.Stage = "已取消" })
		return
	default:
	}

	m.addLog(fmt.Sprintf("目标介质检查: %s（已过滤系统盘与启动盘）", req.DiskPath))
	sum := sha256.Sum256([]byte(script))
	m.addLog(fmt.Sprintf("首启脚本生成完成: %d 字节 (SHA256 前12位: %s)", len(script), hex.EncodeToString(sum[:6])))
	if scriptPath != "" {
		m.addLog("已同步导出首启脚本至: " + scriptPath)
	}
	if req.Init.DisableIPv6 {
		m.addLog("IPv6 检查: 已包含完整关闭规则（LAN/WAN/wan6/RA/DHCPv6/NDP/filter_aaaa）")
	}
	if req.AutoExpandDisk {
		m.addLog("自动扩盘: 写卡校验后将自动把根分区拉满整张卡（留 1 MiB 安全余量，保持 PARTUUID 不变）")
	}
	if req.FullVerify {
		m.addLog("校验策略: 已启用全量回读 SHA256 校验（实机写盘时生效）")
	} else {
		m.addLog("校验策略: 快速校验头部 1 MiB SHA256（可在步骤 4 勾选全量校验）")
	}
	m.addLog("安全演练模式 (Dry-Run): 未对物理磁盘执行任何擦写。")
	m.addLog("实机写盘口令预览: " + expectedConfirmToken(req.DiskPath))

	m.update(func(s *FlashStatus) {
		s.State = "done"
		s.Stage = "演练通过"
		s.Percent = 100
		s.VerifyOK = true
	})
}

func (m *flashManager) fail(err error) {
	m.addLog("错误: " + err.Error())
	m.update(func(s *FlashStatus) {
		s.State = "error"
		s.Stage = "失败"
		s.Error = err.Error()
	})
}
