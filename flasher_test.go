package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExpectedConfirmToken(t *testing.T) {
	if got := expectedConfirmToken(`\\.\PhysicalDrive2`); got != "FLASH PhysicalDrive2" {
		t.Fatalf("unexpected token: %s", got)
	}
	if got := expectedConfirmToken(`/dev/sdb`); got != "FLASH sdb" {
		t.Fatalf("unexpected linux token: %s", got)
	}
}

func TestValidateRealFlashRequestRejectsUnsafe(t *testing.T) {
	// Missing image path
	err := validateRealFlashRequest(FlashRequest{
		DryRun:       false,
		DiskPath:     `\\.\PhysicalDrive2`,
		ConfirmRisk:  true,
		ConfirmToken: "FLASH PhysicalDrive2",
	})
	if err == nil {
		t.Fatal("expected error for missing image path")
	}

	// Simulated disk must always be blocked for real write
	err = validateRealFlashRequest(FlashRequest{
		DryRun:       false,
		ImagePath:    "test.img",
		DiskPath:     "DRYRUN://usb-demo-disk",
		ConfirmRisk:  true,
		ConfirmToken: "FLASH usb-demo-disk",
	})
	if err == nil {
		t.Fatal("expected error for simulated disk")
	}

	// Missing risk confirmation checkbox
	err = validateRealFlashRequest(FlashRequest{
		DryRun:       false,
		ImagePath:    "test.img",
		DiskPath:     `\\.\PhysicalDrive2`,
		ConfirmRisk:  false,
		ConfirmToken: "FLASH PhysicalDrive2",
	})
	if err == nil {
		t.Fatal("expected error when confirmRisk is false")
	}

	// Wrong confirmation token
	err = validateRealFlashRequest(FlashRequest{
		DryRun:       false,
		ImagePath:    "test.img",
		DiskPath:     `\\.\PhysicalDrive2`,
		ConfirmRisk:  true,
		ConfirmToken: "WRONG",
	})
	if err == nil || !strings.Contains(err.Error(), "FLASH PhysicalDrive2") {
		t.Fatalf("expected token hint error, got: %v", err)
	}
}

func TestDryRunSavesInitScriptAndInspectsImage(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "demo.img")
	if err := os.WriteFile(imgPath, buildSyntheticMBRImage("ext4"), 0o644); err != nil {
		t.Fatal(err)
	}

	fm := &flashManager{status: FlashStatus{State: "idle", DryRun: true, Logs: []string{}}}
	err := fm.start(FlashRequest{
		ImagePath:    imgPath,
		DiskPath:     "DRYRUN://usb-demo-disk",
		DryRun:       true,
		SaveInitFile: true,
		Init: InitConfig{
			Mode:        "main_dhcp",
			Hostname:    "MyRouter",
			LanIP:       "192.168.10.1",
			DisableIPv6: true,
		},
	})
	if err != nil {
		t.Fatalf("dry-run start failed: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := fm.getStatus()
		if st.State == "done" {
			if st.InitScriptPath == "" {
				t.Fatal("expected InitScriptPath to be saved")
			}
			data, rErr := os.ReadFile(st.InitScriptPath)
			if rErr != nil {
				t.Fatalf("reading saved init script failed: %v", rErr)
			}
			if !strings.Contains(string(data), "filter_aaaa='1'") {
				t.Fatal("expected thorough IPv6 disable rules in saved script")
			}
			return
		}
		if st.State == "error" {
			t.Fatalf("dry-run failed: %s", st.Error)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("dry-run timed out")
}
