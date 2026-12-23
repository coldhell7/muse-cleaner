//go:build !windows

package proxy

import "testing"

func TestParseScutilProxy(t *testing.T) {
	got := parseScutilProxy(`<dictionary> {
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 0
  SOCKSEnable : 1
  SOCKSPort : 10808
  SOCKSProxy : localhost
}`)
	if len(got) != 2 || got[0].URL() != "socks5://127.0.0.1:10808" || got[1].URL() != "http://127.0.0.1:7890" {
		t.Fatalf("got %+v", got)
	}
	if got := parseScutilProxy("SOCKSEnable : 1\nSOCKSPort : 1080\nSOCKSProxy : 10.0.0.9"); len(got) != 0 {
		t.Fatalf("remote proxy accepted: %+v", got)
	}
}

func TestParseLsofListeners(t *testing.T) {
	got := parseLsofListeners("p10\ncxray\nf5\nn127.0.0.1:10808\nf6\nn[::1]:10809\np11\ncfoo\nf3\nn*:7000\nf4\nn192.168.1.5:9000\nf5\nn[::1]:7000\n")
	if len(got) != 3 || got[0].Port != 7000 || got[1].Process != "xray" || got[2].Host != "::1" {
		t.Fatalf("got %+v", got)
	}
	got[2].Scheme = "http"
	if got[2].URL() != "http://[::1]:10809" {
		t.Fatalf("url %s", got[2].URL())
	}
}

func TestParseRouteInterface(t *testing.T) {
	if got := parseRouteInterface("   route to: 8.8.8.8\n  interface: utun4\n      flags: <UP>\n"); got != "utun4" {
		t.Fatalf("got %q", got)
	}
}
