package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateInitScriptBypass(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:        "bypass",
		Hostname:    "MyRouter",
		LanIP:       "192.168.50.2",
		Netmask:     "255.255.255.0",
		Gateway:     "192.168.50.1",
		DNS:         "223.5.5.5, 119.29.29.29",
		Timezone:    "Asia/Shanghai",
		Mirror:      "tsinghua",
		InstallZhCN: true,
		EnableSSH:   true,
	})

	checks := []string{
		"uci set system.@system[0].hostname='MyRouter'",
		"uci set network.lan.ipaddr='192.168.50.2'",
		"uci set network.lan.gateway='192.168.50.1'",
		"uci set network.lan.dns='223.5.5.5  119.29.29.29'",
		"uci set dhcp.lan.ignore='1'",
		"mirrors.tuna.tsinghua.edu.cn",
		"luci-i18n-base-zh-cn",
		"uci set dropbear.@dropbear[0].enable='1'",
	}
	for _, want := range checks {
		if !strings.Contains(script, want) {
			t.Errorf("expected script to contain %q, got:\n%s", want, script)
		}
	}
}

func TestGenerateInitScriptShellEscaping(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:         "main_pppoe",
		RootPassword: "pa'ss$word",
		PPPoEUser:    "user'1",
		PPPoEPass:    "pw'2",
	})
	if !strings.Contains(script, `'pa'\''ss$word'`) {
		t.Errorf("expected properly escaped password in script:\n%s", script)
	}
	if !strings.Contains(script, "uci set network.wan.proto='pppoe'") {
		t.Errorf("expected pppoe proto in script:\n%s", script)
	}
}

func TestGenerateInitScriptDisableIPv6(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:        "main_dhcp",
		LanIP:       "192.168.1.1",
		DisableIPv6: true,
	})
	checks := []string{
		"network.globals.ula_prefix",
		"network.lan.delegate='0'",
		"network.lan.ipv6='0'",
		"network.wan.ipv6='0'",
		"network.wan6.disabled='1'",
		"dhcp.lan.ra='disabled'",
		"dhcp.lan.dhcpv6='disabled'",
		"dhcp.lan.ndp='disabled'",
		"dhcp.@dnsmasq[0].filter_aaaa='1'",
	}
	for _, want := range checks {
		if !strings.Contains(script, want) {
			t.Errorf("expected IPv6 disable rule %q in script:\n%s", want, script)
		}
	}
}

func TestGenerateExpandScriptCoverage(t *testing.T) {
	full := generateInitScript(InitConfig{
		Mode:       "main_dhcp",
		AutoExpand: true,
	})
	checks := []string{
		"/root/expand-storage.sh",
		"mmcblk*p[0-9]*",
		"nvme*p[0-9]*",
		"resizepart",
		"resize2fs",
		"rf_overlay",
		"fstab.rf_overlay.target='/overlay'",
		"--install-deps",
		"--apply",
	}
	for _, want := range checks {
		if !strings.Contains(full, want) {
			t.Errorf("expected expand script to contain %q", want)
		}
	}
}

func TestGenerateInitScriptBypassDHCP(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:        "bypass_dhcp",
		LanIP:       "192.168.1.2",
		Gateway:     "192.168.1.1",
		DNS:         "223.5.5.5, 119.29.29.29",
		DisableIPv6: true,
	})
	checks := []string{
		"uci set network.lan.gateway='192.168.1.1'",
		"uci set dhcp.lan.ignore='0'",
		"uci set dhcp.lan.force='1'",
		"uci add_list dhcp.lan.dhcp_option='3,192.168.1.2'",
		"uci add_list dhcp.lan.dhcp_option='6,192.168.1.2'",
		"dhcp.@dnsmasq[0].filter_aaaa='1'",
	}
	for _, want := range checks {
		if !strings.Contains(script, want) {
			t.Errorf("expected bypass_dhcp script to contain %q, got:\n%s", want, script)
		}
	}
}

func TestGenerateInitScriptWANAutoDetectAndReload(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:      "main_pppoe",
		PPPoEUser: "u1",
		PPPoEPass: "p1",
	})
	if !strings.Contains(script, "FREE_CNT") || !strings.Contains(script, "/etc/init.d/network reload") {
		t.Fatalf("expected x86 WAN auto-detect and network reload in script:\n%s", script)
	}
	cmd := generateApplyCommand(InitConfig{LanIP: "192.168.1.2"})
	if !strings.Contains(cmd, "StrictHostKeyChecking=no") {
		t.Fatalf("expected host key bypass for re-flashed routers in apply command: %s", cmd)
	}
}

func TestGeneratedShellScriptsPassSyntaxCheck(t *testing.T) {
	shPath, err := exec.LookPath("sh")
	if err != nil {
		if _, statErr := os.Stat(`C:\Program Files\Git\bin\sh.exe`); statErr == nil {
			shPath = `C:\Program Files\Git\bin\sh.exe`
		} else {
			t.Skip("sh not available on this host")
		}
	}
	dir := t.TempDir()
	modes := []string{"bypass_dhcp", "bypass", "main_dhcp", "main_pppoe"}
	for _, m := range modes {
		script := generateInitScript(InitConfig{
			Mode:         m,
			Hostname:     "SoftRouter",
			LanIP:        "192.168.50.2",
			Gateway:      "192.168.50.1",
			DNS:          "223.5.5.5, 119.29.29.29",
			RootPassword: "p'a$s\"w",
			PPPoEUser:    "user'1",
			PPPoEPass:    "pw'2",
			Mirror:       "tsinghua",
			InstallZhCN:  true,
			EnableSSH:    true,
			AutoExpand:   true,
			DisableIPv6:  true,
			BridgeAllLAN:  true,
			PerfBoost:     true,
			SetupPassWall: true,
		})
		p := filepath.Join(dir, "init-"+m+".sh")
		if err := os.WriteFile(p, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(shPath, "-n", p).CombinedOutput(); err != nil {
			t.Fatalf("sh -n failed for mode %s: %v\n%s", m, err, string(out))
		}
	}
	ep := filepath.Join(dir, "expand-storage.sh")
	if err := os.WriteFile(ep, []byte(generateExpandScript()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(shPath, "-n", ep).CombinedOutput(); err != nil {
		t.Fatalf("sh -n failed for expand-storage.sh: %v\n%s", err, string(out))
	}
}

func TestGoldenProfileBridgeAndPerfBoost(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:         "bypass_dhcp",
		Hostname:     "ImmortalWrt",
		LanIP:        "192.168.50.2",
		Gateway:      "192.168.50.1",
		DNS:          "192.168.50.1",
		DisableIPv6:  true,
		BridgeAllLAN: true,
		PerfBoost:    true,
	})
	checks := []string{
		"uci -q delete network.wan",
		"uci -q delete network.wan6",
		"network.@device[$LAN_DEV_IDX].ports",
		"network.globals.packet_steering='1'",
		"firewall.@defaults[0].fullcone='1'",
		"firewall.@defaults[0].fullcone6='0'",
		"firewall.@defaults[0].flow_offloading='1'",
		"firewall.@defaults[0].flow_offloading_hw='1'",
		"firewall.@defaults[0].drop_invalid='0'",
		"uci -q delete network.globals.ula_prefix",
	}
	for _, want := range checks {
		if !strings.Contains(script, want) {
			t.Errorf("expected golden profile to contain %q", want)
		}
	}
}

func TestSafetyProtectionsApkAndRollback(t *testing.T) {
	script := generateInitScript(InitConfig{
		Mode:        "bypass_dhcp",
		Mirror:      "tsinghua",
		InstallZhCN: true,
		AutoExpand:  true,
		DisableIPv6: true,
	})
	checks := []string{
		"/root/routerflash-backup",
		"/root/restore-original.sh",
		"distfeeds.list",
		"apk add luci-i18n-base-zh-cn",
		"opkg install luci-i18n-base-zh-cn",
		"apk add parted e2fsprogs resize2fs",
	}
	for _, want := range checks {
		if !strings.Contains(script, want) {
			t.Errorf("expected safety protection %q in script", want)
		}
	}
}
