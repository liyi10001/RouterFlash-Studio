package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratePassWallSetupScript(t *testing.T) {
	s := generatePassWallSetupScript()
	checks := []string{
		"openwrt-passwall-build",
		"ipk.pub",
		"apk.pub",
		"https-dns-proxy",
		"127.0.0.1",
		"5053",
		"5054",
		"dns.alidns.com",
		"doh.pub",
		"update_dnsmasq_config '-'",
		"chinadns-ng",
		"filter_proxy_ipv6='1'",
		"remote_dns='1.1.1.1'",
		"enabled='0'",
	}
	for _, want := range checks {
		if !strings.Contains(s, want) {
			t.Errorf("expected setup-passwall.sh to contain %q", want)
		}
	}

	// Ensure POSIX sh syntax is clean when sh is available.
	shPath, err := exec.LookPath("sh")
	if err != nil {
		if _, statErr := os.Stat(`C:\Program Files\Git\bin\sh.exe`); statErr == nil {
			shPath = `C:\Program Files\Git\bin\sh.exe`
		} else {
			return
		}
	}
	p := filepath.Join(t.TempDir(), "setup-passwall.sh")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(shPath, "-n", p).CombinedOutput(); err != nil {
		t.Fatalf("sh -n failed for setup-passwall.sh: %v\n%s", err, string(out))
	}
}
