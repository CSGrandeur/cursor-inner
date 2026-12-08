//go:build windows

package winproc

import (
	"encoding/binary"
	"net/netip"
	"testing"

	"golang.org/x/sys/windows"
)

func TestParseTCPTableIPv4AndIPv6Offsets(t *testing.T) {
	// IPv4: MIB_TCPROW_OWNER_PID (24B)
	buf4 := make([]byte, 4+24)
	binary.LittleEndian.PutUint32(buf4[0:4], 1)
	row4 := buf4[4:]
	binary.LittleEndian.PutUint32(row4[0:4], 5) // ESTAB
	copy(row4[4:8], []byte{192, 168, 1, 10})    // local addr
	row4[8], row4[9] = 0xC4, 0x3A               // local port 50234 (network byte order)
	copy(row4[12:16], []byte{23, 213, 45, 219}) // remote addr
	row4[16], row4[17] = 0x01, 0xBB             // remote port 443 (network byte order)
	binary.LittleEndian.PutUint32(row4[20:24], 48504)

	got4 := parseTCPTable(buf4, windows.AF_INET)
	if len(got4) != 1 {
		t.Fatalf("v4 len=%d want 1", len(got4))
	}
	c4 := got4[0]
	if c4.LocalPort != 50234 || c4.RemotePort != 443 || c4.PID != 48504 || c4.Listen || c4.RemoteIP != netip.MustParseAddr("23.213.45.219") {
		t.Fatalf("unexpected v4 conn: %+v", c4)
	}

	// IPv6: MIB_TCP6ROW_OWNER_PID (56B)
	buf6 := make([]byte, 4+56)
	binary.LittleEndian.PutUint32(buf6[0:4], 1)
	row6 := buf6[4:]
	row6[15] = 1                    // ::1 local
	row6[20], row6[21] = 0x9B, 0x49 // local port 39753
	copy(row6[24:40], netip.MustParseAddr("2606:2800:220:1:248:1893:25c8:1946").AsSlice())
	row6[44], row6[45] = 0x01, 0xBB               // remote port 443
	binary.LittleEndian.PutUint32(row6[48:52], 2) // LISTEN
	binary.LittleEndian.PutUint32(row6[52:56], 12345)

	got6 := parseTCPTable(buf6, windows.AF_INET6)
	if len(got6) != 1 {
		t.Fatalf("v6 len=%d want 1", len(got6))
	}
	c6 := got6[0]
	if c6.LocalPort != 39753 || c6.RemotePort != 443 || c6.PID != 12345 || !c6.Listen || c6.RemoteIP != netip.MustParseAddr("2606:2800:220:1:248:1893:25c8:1946") {
		t.Fatalf("unexpected v6 conn: %+v", c6)
	}
}
