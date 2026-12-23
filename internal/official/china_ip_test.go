package official

import (
	"net/netip"
	"testing"
)

func TestChinaIPTableInvariants(t *testing.T) {
	if len(chinaIPv4Ranges) < 2000 {
		t.Fatalf("chinaIPv4Ranges too small: %d", len(chinaIPv4Ranges))
	}
	if len(chinaIPv6HighRanges) < 500 {
		t.Fatalf("chinaIPv6HighRanges too small: %d", len(chinaIPv6HighRanges))
	}
	for i, r := range chinaIPv4Ranges {
		if r[0] > r[1] {
			t.Fatalf("chinaIPv4Ranges[%d] inverted: %#x > %#x", i, r[0], r[1])
		}
		if i > 0 && r[0] <= chinaIPv4Ranges[i-1][1] {
			t.Fatalf("chinaIPv4Ranges[%d] not strictly increasing: prevEnd=%#x curStart=%#x", i, chinaIPv4Ranges[i-1][1], r[0])
		}
	}
	for i, r := range chinaIPv6HighRanges {
		if r[0] > r[1] {
			t.Fatalf("chinaIPv6HighRanges[%d] inverted: %#x > %#x", i, r[0], r[1])
		}
		if i > 0 && r[0] <= chinaIPv6HighRanges[i-1][1] {
			t.Fatalf("chinaIPv6HighRanges[%d] not strictly increasing: prevEnd=%#x curStart=%#x", i, chinaIPv6HighRanges[i-1][1], r[0])
		}
	}
}

func TestIsChinaIP(t *testing.T) {
	cnCases := []string{
		"119.29.29.29",     // DNSPod
		"223.5.5.5",        // AliDNS
		"114.114.114.114",  // 114DNS
		"180.76.76.76",     // Baidu DNS
		"1.2.4.8",          // CNNIC SDNS
		"::ffff:223.5.5.5", // IPv4-mapped IPv6
		"2402:4e00::1",     // Tencent Cloud IPv6
		"2400:3200::1",     // AliDNS IPv6
		"2408:8000::1",     // China Unicom IPv6
		"2409:8000::1",     // China Mobile IPv6
		"240e::1",          // China Telecom IPv6
		"2001:da8::1",      // CERNET2 IPv6
	}
	for _, s := range cnCases {
		ip := netip.MustParseAddr(s)
		if !IsChinaIP(ip) {
			t.Errorf("IsChinaIP(%s) = false, want true", s)
		}
		if got := ForHost(s); got != Inspect {
			t.Errorf("ForHost(%s) = %v, want inspect", s, got)
		}
	}

	nonCNCases := []struct {
		ip   string
		want Route
	}{
		{"1.1.1.1", Proxy},
		{"8.8.8.8", Proxy},
		{"93.184.216.34", Proxy},
		{"104.18.18.125", Proxy},
		{"142.251.152.119", Proxy},
		{"74.125.247.128", Proxy}, // TURNMedia
		{"203.208.40.66", Proxy},  // Google Beijing AS24424 (explicitly excluded)
		{"198.18.0.7", Proxy},     // FakeIP4
		{"203.0.113.9", Proxy},    // RFC5737 TEST-NET-3
		{"2001:4860:4860::8888", Proxy},
		{"2001:4860:4864::1", Proxy}, // TURNMedia v6
		{"2001:db8::1", Proxy},       // RFC3849
		{"fc00::5", Proxy},           // FakeIP6
		{"127.0.0.1", Direct},
		{netip.AddrFrom4([4]byte{10, 1, 2, 3}).String(), Direct},
		{netip.AddrFrom4([4]byte{192, 168, 1, 1}).String(), Direct},
		{netip.AddrFrom4([4]byte{172, 16, 0, 1}).String(), Direct},
		{netip.AddrFrom4([4]byte{100, 64, 0, 1}).String(), Direct},
		{"::1", Direct},
		{"fe80::1", Direct},
	}
	for _, tc := range nonCNCases {
		ip := netip.MustParseAddr(tc.ip)
		if IsChinaIP(ip) {
			t.Errorf("IsChinaIP(%s) = true, want false", tc.ip)
		}
		if got := ForHost(tc.ip); got != tc.want {
			t.Errorf("ForHost(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}

	if IsChinaIP(netip.Addr{}) {
		t.Error("zero Addr must not match IsChinaIP")
	}
	if !IsChinaIPString("[2400:3200::1]") {
		t.Error("IsChinaIPString should accept bracketed IPv6")
	}
	if IsChinaIPString("example.com") {
		t.Error("IsChinaIPString should reject hostnames")
	}
}
