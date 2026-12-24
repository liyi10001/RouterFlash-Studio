package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strings"
)

// detectDefaultGateway detects the local host's current IPv4 default gateway (typically the hard router).
func detectDefaultGateway() string {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		ps := `(Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue | Sort-Object RouteMetric | Select-Object -First 1 -ExpandProperty NextHop)`
		cmd = exec.Command("powershell", "-NoProfile", "-Command", ps)
		hideCmdWindow(cmd)
	case "linux":
		cmd = exec.Command("sh", "-c", "ip -4 route show default | awk '{print $3; exit}'")
	default:
		return ""
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	ip := strings.TrimSpace(string(out))
	if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() != nil {
		return ip
	}
	return ""
}

// suggestSiblingIP turns e.g. "192.168.31.1" into "192.168.31.2" (or ".3" if gateway ends in .2).
func suggestSiblingIP(gw string) string {
	parsed := net.ParseIP(strings.TrimSpace(gw))
	if parsed == nil {
		return ""
	}
	v4 := parsed.To4()
	if v4 == nil {
		return ""
	}
	if v4[3] == 2 {
		v4[3] = 3
	} else {
		v4[3] = 2
	}
	return v4.String()
}

// DiskInfo represents a removable target drive candidate.
type DiskInfo struct {
	Number       int      `json:"number"`       // Windows PhysicalDrive number (-1 on non-Windows)
	Path         string   `json:"path"`         // e.g. \\.\PhysicalDrive1 or /dev/sdb
	Name         string   `json:"name"`         // Human-friendly model name
	SizeBytes    int64    `json:"sizeBytes"`    // Raw size in bytes
	SizeHuman    string   `json:"sizeHuman"`    // Formatted size
	BusType      string   `json:"busType"`      // USB / SD / Simulated
	DriveLetters []string `json:"driveLetters"` // Mounted letters on Windows (e.g. ["E","F"])
	Removable    bool     `json:"removable"`
	IsSystem     bool     `json:"isSystem"`
	Simulated    bool     `json:"simulated"`
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func detectRemovableDisks() []DiskInfo {
	var disks []DiskInfo
	switch runtime.GOOS {
	case "windows":
		disks = detectWindowsDisks()
	case "linux":
		disks = detectLinuxDisks()
	}

	// Never crash or show empty confusing UI when testing without a USB stick plugged in.
	if len(disks) == 0 {
		disks = append(disks, DiskInfo{
			Number:       -1,
			Path:         "DRYRUN://usb-demo-disk",
			Name:         "演示模式 · 虚拟 U 盘（未检测到实体可移动盘）",
			SizeBytes:    32 * 1024 * 1024 * 1024,
			SizeHuman:    "32.0 GiB",
			BusType:      "Simulated",
			DriveLetters: []string{},
			Removable:    true,
			IsSystem:     false,
			Simulated:    true,
		})
	}
	return disks
}

func detectWindowsDisks() []DiskInfo {
	ps := `Get-Disk | Where-Object { -not $_.IsSystem -and -not $_.IsBoot -and ($_.BusType -eq 'USB' -or $_.BusType -eq 'SD') } | ForEach-Object { $letters = @(Get-Partition -DiskNumber $_.Number -ErrorAction SilentlyContinue | Where-Object { $_.DriveLetter } | ForEach-Object { [string]$_.DriveLetter }); [PSCustomObject]@{ Number=$_.Number; FriendlyName=$_.FriendlyName; Size=[int64]$_.Size; BusType=[string]$_.BusType; DriveLetters=$letters } } | ConvertTo-Json -Compress -Depth 3`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil
	}

	type winDisk struct {
		Number       int      `json:"Number"`
		FriendlyName string   `json:"FriendlyName"`
		Size         int64    `json:"Size"`
		BusType      string   `json:"BusType"`
		DriveLetters []string `json:"DriveLetters"`
	}

	raw := strings.TrimSpace(string(out))
	var parsed []winDisk
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return nil
		}
	} else {
		var single winDisk
		if err := json.Unmarshal([]byte(raw), &single); err != nil {
			return nil
		}
		parsed = append(parsed, single)
	}

	disks := make([]DiskInfo, 0, len(parsed))
	for _, d := range parsed {
		letters := d.DriveLetters
		if letters == nil {
			letters = []string{}
		}
		disks = append(disks, DiskInfo{
			Number:       d.Number,
			Path:         fmt.Sprintf(`\\.\PhysicalDrive%d`, d.Number),
			Name:         d.FriendlyName,
			SizeBytes:    d.Size,
			SizeHuman:    formatBytes(d.Size),
			BusType:      d.BusType,
			DriveLetters: letters,
			Removable:    true,
			IsSystem:     false,
			Simulated:    false,
		})
	}
	return disks
}

// verifyWindowsDiskSafe re-queries PowerShell immediately before any destructive operation.
func verifyWindowsDiskSafe(diskPath string) (*DiskInfo, error) {
	var target *DiskInfo
	disks := detectWindowsDisks()
	for i := range disks {
		if strings.EqualFold(disks[i].Path, diskPath) {
			copyDisk := disks[i]
			target = &copyDisk
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("安全拦截：目标磁盘 %s 不在当前可移动非系统盘列表中（可能为系统盘、已拔出或非 USB/SD 设备）", diskPath)
	}
	if target.IsSystem || target.Simulated || target.Number < 0 {
		return nil, fmt.Errorf("安全拦截：拒绝写入磁盘 %s", diskPath)
	}
	return target, nil
}

func detectLinuxDisks() []DiskInfo {
	out, err := exec.Command("lsblk", "-J", "-b", "-d", "-o", "NAME,MODEL,SIZE,RM,TRAN,TYPE").Output()
	if err != nil {
		return nil
	}
	var resp struct {
		BlockDevices []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
			Size  int64  `json:"size"`
			RM    bool   `json:"rm"`
			Tran  string `json:"tran"`
			Type  string `json:"type"`
		} `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil
	}
	disks := make([]DiskInfo, 0)
	for _, d := range resp.BlockDevices {
		if d.Type != "disk" {
			continue
		}
		if !d.RM && d.Tran != "usb" {
			continue
		}
		name := strings.TrimSpace(d.Model)
		if name == "" {
			name = "USB Storage"
		}
		disks = append(disks, DiskInfo{
			Number:       -1,
			Path:         "/dev/" + d.Name,
			Name:         name,
			SizeBytes:    d.Size,
			SizeHuman:    formatBytes(d.Size),
			BusType:      strings.ToUpper(d.Tran),
			DriveLetters: []string{},
			Removable:    true,
			IsSystem:     false,
			Simulated:    false,
		})
	}
	return disks
}
