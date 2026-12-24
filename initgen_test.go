package main

import (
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
