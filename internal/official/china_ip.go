package official

import (
	"encoding/binary"
	"net/netip"
	"sort"
)

// IsChinaIP 报告 ip 是否属于内置的中国大陆公网 IPv4/IPv6 网段。
// 内网预留、TUN fake-ip、Google TURN 媒体网段与 Google 北京段均排除在外，避免误判。
func IsChinaIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	if Reserved(ip) || IsFakeIP(ip) || IsTURNMedia(ip) {
		return false
	}
	if ip.Is4() {
		a := ip.As4()
		v := binary.BigEndian.Uint32(a[:])
		i := sort.Search(len(chinaIPv4Ranges), func(i int) bool {
			return chinaIPv4Ranges[i][1] >= v
		})
		return i < len(chinaIPv4Ranges) && chinaIPv4Ranges[i][0] <= v
	}
	if ip.Is6() {
		a := ip.As16()
		hi := binary.BigEndian.Uint64(a[:8])
		i := sort.Search(len(chinaIPv6HighRanges), func(i int) bool {
			return chinaIPv6HighRanges[i][1] >= hi
		})
		return i < len(chinaIPv6HighRanges) && chinaIPv6HighRanges[i][0] <= hi
	}
	return false
}

// IsChinaIPString 报告去掉方括号与空白后的 host 是否为国内公网 IP 字面量。
func IsChinaIPString(host string) bool {
	ip, err := netip.ParseAddr(normalize(host))
	if err != nil {
		return false
	}
	return IsChinaIP(ip)
}
