//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

func hideCmdWindow(cmd *exec.Cmd) {}

func isAdmin() bool {
	return os.Geteuid() == 0
}

func relaunchElevated() error {
	return errors.New("当前系统请使用 sudo 运行本程序以获取写盘权限")
}

func writeImageToPhysicalDisk(ctx context.Context, imagePath string, info *ImageInfo, diskPath string, fullVerify, autoExpandDisk bool, m *flashManager) (bool, error) {
	return false, errors.New("当前版本实机裸盘写入仅已完成 Windows 驱动，Linux/macOS 实机写盘将在下一版本补齐")
}

func ejectPhysicalDisk(diskPath string) error {
	return errors.New("当前平台暂未内置安全弹出调用，请使用系统命令卸载设备")
}
