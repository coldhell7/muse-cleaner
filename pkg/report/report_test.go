package report

import (
	"strings"
	"testing"
)

func TestRedactSanitizesButKeepsDebugSignal(t *testing.T) {
	in := "user ano at DESKTOP-DB3CMSJ path C:\\Users\\ano\\AppData\\Local\\Packages\\Facebook.Muse_x\\LocalState mail a.b@example.com exit 185.22.33.44 ipv6 2001:db8:85a3::8a2e:370:7334 lo6 ::1 ts 2026-12-21 18:20:49 +0000 proxy socks5://127.0.0.1:10808 mac AA:BB:CC:DD:EE:FF uuid 123e4567-e89b-12d3-a456-426614174000 Authorization: Bearer abcdef0123456789 package Facebook.Muse_6.36.100.0_x64__8xx8rvfyw5nnt"
	out := Redact(in)
	for _, leak := range []string{"example.com", "185.22.33.44", "2001:db8:85a3::8a2e:370:7334", "AA:BB", "123e4567", "abcdef0123456789", `C:\Users`} {
		if strings.Contains(out, leak) {
			t.Fatalf("leaked %q in %q", leak, out)
		}
	}
	for _, keep := range []string{"127.0.0.1:10808", "185.22.x.x", "Facebook.Muse_6.36.100.0", "18:20:49", "<ipv6>", "::1"} {
		if !strings.Contains(out, keep) {
			t.Fatalf("lost debug signal %q in %q", keep, out)
		}
	}
}
