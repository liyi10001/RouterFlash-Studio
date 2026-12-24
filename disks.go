package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// DiskInfo represents a removable target drive candidate.
type DiskInfo struct {
	Path      string `json:"path"`      // e.g. \\.\PhysicalDrive1 or /dev/sdb
	Name      string `json:"name"`      // Human-friendly model name
	SizeBytes int64  `json:"sizeBytes"` // Raw size in bytes
	SizeHuman string `json:"sizeHuman"` // Formatted size
	BusType   string `json:"busType"`   // USB / SD / Simulated
	Removable bool   `json:"removable"`
	IsSystem  bool   `json:"isSystem"`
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
			Path:      "DRYRUN://usb-demo-disk",
			Name:      "演示模式 · 虚拟 U 盘（未检测到实体可移动盘）",
			SizeBytes: 32 * 1024 * 1024 * 1024,
			SizeHuman: "32.0 GiB",
			BusType:   "Simulated",
			Removable: true,
			IsSystem:  false,
		})
	}
	return disks
}

func detectWindowsDisks() []DiskInfo {
	ps := `Get-Disk | Where-Object { -not $_.IsSystem -and -not $_.IsBoot -and ($_.BusType -eq 'USB' -or $_.BusType -eq 'SD') } | Select-Object Number,FriendlyName,Size,BusType | ConvertTo-Json -Compress`
	out, err := exec.Command("powershell", "-NoProfile", "-Command", ps).Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil
	}

	type winDisk struct {
		Number       int    `json:"Number"`
		FriendlyName string `json:"FriendlyName"`
		Size         int64  `json:"Size"`
		BusType      string `json:"BusType"`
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
		disks = append(disks, DiskInfo{
			Path:      fmt.Sprintf(`\\.\PhysicalDrive%d`, d.Number),
			Name:      d.FriendlyName,
			SizeBytes: d.Size,
			SizeHuman: formatBytes(d.Size),
			BusType:   d.BusType,
			Removable: true,
			IsSystem:  false,
		})
	}
	return disks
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
			Path:      "/dev/" + d.Name,
			Name:      name,
			SizeBytes: d.Size,
			SizeHuman: formatBytes(d.Size),
			BusType:   strings.ToUpper(d.Tran),
			Removable: true,
			IsSystem:  false,
		})
	}
	return disks
}
