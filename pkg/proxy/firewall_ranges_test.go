//go:build windows

package proxy

import "testing"

func TestRangesCoverNonLoopback(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"as-written", NonLoopbackRanges, true},
		{"spaces", "0.0.0.0-126.255.255.255, 128.0.0.0-255.255.255.255, ::2-7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff, 8000::-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", true},
		{"expanded-v6", "0.0.0.0-126.255.255.255,128.0.0.0-255.255.255.255,0:0:0:0:0:0:0:2-7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,8000:0:0:0:0:0:0:0-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", true},
		{"with-unspecified", "::," + NonLoopbackRanges, true},
		{"cidr-superset", "0.0.0.0/1,128.0.0.0/1,::/1,8000::/1", true},
		{"missing-v6-high", "0.0.0.0-126.255.255.255,128.0.0.0-255.255.255.255,::2-7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", false},
		{"v4-only", "0.0.0.0-126.255.255.255,128.0.0.0-255.255.255.255", false},
		{"gap-v4", "0.0.0.0-100.0.0.0,128.0.0.0-255.255.255.255,::2-7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,8000::-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", false},
		{"garbage", "not-an-address", false},
		{"empty", "", false},
	}
	for _, c := range cases {
		if got := rangesCoverNonLoopback(c.in); got != c.want {
			t.Errorf("%s: rangesCoverNonLoopback(%q) = %v, want %v", c.name, c.in, got, c.want)
		}
	}
}
