package report

import (
	"strings"
	"testing"
)

func TestRedactSanitizesButKeepsDebugSignal(t *testing.T) {
	in := "user ano at DESKTOP-DB3CMSJ path C:\\Users\\ano\\AppData\\Local\\Packages\\Facebook.Muse_x\\LocalState mail a.b@example.com exit 185.22.33.44 proxy socks5://127.0.0.1:10808 mac AA:BB:CC:DD:EE:FF uuid 123e4567-e89b-12d3-a456-426614174000 Authorization: Bearer abcdef0123456789 package Facebook.Muse_6.36.100.0_x64__8xx8rvfyw5nnt at 18:03:04 ipv6 2001:db8::1"
	out := Redact(in)
	for _, leak := range []string{"2001:db8", "example.com", "185.22.33.44", "AA:BB", "123e4567", "abcdef0123456789", `C:\Users`} {
		if strings.Contains(out, leak) {
			t.Fatalf("leaked %q in %q", leak, out)
		}
	}
	for _, keep := range []string{"127.0.0.1:10808", "185.22.x.x", "Facebook.Muse_6.36.100.0", "18:03:04"} {
		if !strings.Contains(out, keep) {
			t.Fatalf("lost debug signal %q in %q", keep, out)
		}
	}
}
