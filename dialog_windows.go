//go:build windows

package main

import (
	"os/exec"
	"strings"
)

func openImageFileDialog() (string, error) {
	ps := `Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.OpenFileDialog; $f.Title = '选择软路由固件镜像 (.img / .img.gz)'; $f.Filter = 'Firmware Images (*.img;*.img.gz;*.gz)|*.img;*.img.gz;*.gz|All Files (*.*)|*.*'; if ($f.ShowDialog() -eq 'OK') { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Write-Output $f.FileName }`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-Command", ps)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
