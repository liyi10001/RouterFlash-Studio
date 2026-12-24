package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAndWriteSliceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "raw.img")
	orig := buildSyntheticMBRImage("ext4")
	if err := os.WriteFile(imgPath, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	slicePath := filepath.Join(dir, "part.ext4")
	offset := int64(2048 * 512)
	size := int64(2048 * 512)
	if err := extractFileSlice(imgPath, offset, size, slicePath); err != nil {
		t.Fatalf("extractFileSlice failed: %v", err)
	}

	// Reject size mismatch on writeback.
	badSlice := filepath.Join(dir, "bad.ext4")
	if err := os.WriteFile(badSlice, []byte("too short"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFileSliceBack(imgPath, offset, size, badSlice); err == nil {
		t.Fatal("expected error for mismatched slice size")
	}

	// Round-trip identical size should succeed.
	if err := writeFileSliceBack(imgPath, offset, size, slicePath); err != nil {
		t.Fatalf("writeFileSliceBack failed: %v", err)
	}
}

func TestInjectInitFallsBackToCompanionBundle(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "openwrt-squashfs.img")
	if err := os.WriteFile(imgPath, buildSyntheticMBRImage("squashfs"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := injectInitIntoImage(imgPath, InitConfig{
		Mode:        "main_dhcp",
		Hostname:    "BundleTest",
		LanIP:       "192.168.2.1",
		DisableIPv6: true,
	})
	if err != nil {
		t.Fatalf("injectInitIntoImage failed: %v", err)
	}
	if !res.OK || res.Mode != "companion_bundle" || !res.Verified {
		t.Fatalf("unexpected inject result: %+v", res)
	}
	if res.ScriptPath == "" || res.BundleDir == "" {
		t.Fatalf("expected bundle paths to be populated: %+v", res)
	}
	scriptBytes, err := os.ReadFile(res.ScriptPath)
	if err != nil {
		t.Fatalf("failed reading bundle script: %v", err)
	}
	if !strings.Contains(string(scriptBytes), "BundleTest") || !strings.Contains(string(scriptBytes), "filter_aaaa='1'") {
		t.Fatalf("bundle script missing expected config: %s", string(scriptBytes))
	}
}
