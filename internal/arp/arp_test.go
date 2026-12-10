package arp

import (
	"reflect"
	"testing"
)

// Saída real do Windows em português (acentos vêm em outra página de código; não importa).
const windowsPT = `
Interface: 169.254.83.107 --- 0x8
  Endere�o IP           Endere�o f�sico       Tipo
  169.254.255.255                             est�tico
  224.0.0.22                                  est�tico

Interface: 192.168.243.1 --- 0x9
  Endere�o IP           Endere�o f�sico       Tipo
  192.168.243.255       ff-ff-ff-ff-ff-ff     est�tico
  224.0.0.22            01-00-5e-00-00-16     est�tico

Interface: 192.168.100.65 --- 0x14
  Endere�o IP           Endere�o f�sico       Tipo
  192.168.100.1         6c-44-2a-d9-71-a6     din�mico
  192.168.100.8         A8-B5-7C-FE-2A-5C     din�mico
  192.168.100.255       ff-ff-ff-ff-ff-ff     est�tico
`

func TestParseWindows(t *testing.T) {
	got := ParseWindows(windowsPT)
	want := []Entry{
		{IP: "192.168.100.1", MAC: "6c:44:2a:d9:71:a6", Iface: "192.168.100.65"},
		{IP: "192.168.100.8", MAC: "a8:b5:7c:fe:2a:5c", Iface: "192.168.100.65"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseWindowsEnglish(t *testing.T) {
	got := ParseWindows("\nInterface: 10.0.0.5 --- 0x3\n  Internet Address      Physical Address      Type\n  10.0.0.1              00-11-22-33-44-55     dynamic\n")
	if len(got) != 1 || got[0].IP != "10.0.0.1" || got[0].MAC != "00:11:22:33:44:55" || got[0].Iface != "10.0.0.5" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseBSD(t *testing.T) {
	text := `? (192.168.1.1) at 6c:44:2a:d9:71:a6 on en0 ifscope [ethernet]
? (192.168.1.20) at a8:b5:7c:fe:2a:5 on en0 ifscope [ethernet]
? (192.168.1.30) at (incomplete) on en0 ifscope [ethernet]
? (192.168.1.255) at ff:ff:ff:ff:ff:ff on en0 ifscope [ethernet]
? (224.0.0.251) at 1:0:5e:0:0:fb on en0 ifscope permanent [ethernet]
`
	got := ParseBSD(text)
	want := []Entry{
		{IP: "192.168.1.1", MAC: "6c:44:2a:d9:71:a6", Iface: "en0"},
		{IP: "192.168.1.20", MAC: "a8:b5:7c:fe:2a:05", Iface: "en0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseLinuxProc(t *testing.T) {
	text := `IP address       HW type     Flags       HW address            Mask     Device
192.168.1.1      0x1         0x2         6c:44:2a:d9:71:a6     *        wlan0
192.168.1.9      0x1         0x0         00:00:00:00:00:00     *        wlan0
192.168.1.10     0x1         0x6         a8:b5:7c:fe:2a:5c     *        eth0
`
	got := ParseLinuxProc(text)
	want := []Entry{
		{IP: "192.168.1.1", MAC: "6c:44:2a:d9:71:a6", Iface: "wlan0"},
		{IP: "192.168.1.10", MAC: "a8:b5:7c:fe:2a:5c", Iface: "eth0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestNormalizeMAC(t *testing.T) {
	cases := map[string]string{
		"A8-B5-7C-FE-2A-5C":  "a8:b5:7c:fe:2a:5c",
		"0:1:2:3:4:5":        "00:01:02:03:04:05",
		"a8:b5:7c:fe:2a":     "",
		"zz:b5:7c:fe:2a:5c":  "",
		"a8:b5:7c:fe:2a:5cc": "",
	}
	for in, want := range cases {
		if got := NormalizeMAC(in); got != want {
			t.Errorf("%q → %q, queria %q", in, got, want)
		}
	}
}

func TestParseIPNeigh(t *testing.T) {
	text := `192.168.1.1 dev wlan0 lladdr 6c:44:2a:d9:71:a6 used 30/12/5 probes 1 REACHABLE
192.168.1.9 dev wlan0  used 7/1007/6 probes 6 FAILED
192.168.1.20 dev eth0 lladdr a8:b5:7c:fe:2a:5c ref 1 used 400/350/300 probes 0 STALE
192.168.1.30 dev eth0 lladdr 00:11:22:33:44:55 PERMANENT
192.168.1.40 dev eth0 lladdr 00:11:22:33:44:66 used 1/1/1 probes 0 PERMANENT
`
	got := ParseIPNeigh(text)
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got[0].IP != "192.168.1.1" || got[0].Iface != "wlan0" || got[0].SeenMs == nil || *got[0].SeenMs != 12000 {
		t.Fatalf("reachable: %+v", got[0])
	}
	if *got[1].SeenMs != 350000 {
		t.Fatalf("stale: %+v", got[1])
	}
	if got[2].IP != "192.168.1.40" || got[2].SeenMs != nil {
		t.Fatalf("permanent sem tempo: %+v", got[2])
	}
}

// Kernels novos (ex.: WSL 6.18) colam "probes" no número: "used 14/2/14probes 4".
func TestParseIPNeighProbesGlued(t *testing.T) {
	got := ParseIPNeigh("172.30.48.1 dev eth0 lladdr 00:15:5d:5a:be:e4  ref 1 used 14/2/14probes 4 REACHABLE \n")
	if len(got) != 1 || got[0].MAC != "00:15:5d:5a:be:e4" || got[0].SeenMs == nil || *got[0].SeenMs != 2000 {
		t.Fatalf("got %+v", got)
	}
}

// row monta uma linha MIB_IPNET_ROW2 de 88 bytes.
func row(ip [4]byte, mac []byte, ifIndex, state, reach uint32) []byte {
	r := make([]byte, winRowSize)
	r[0] = 2
	copy(r[4:8], ip[:])
	put32(r[28:], ifIndex)
	copy(r[40:], mac)
	put32(r[72:], uint32(len(mac)))
	put32(r[76:], state)
	put32(r[84:], reach)
	return r
}

func put32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func TestParseIpNetTable2(t *testing.T) {
	rows := [][]byte{
		row([4]byte{192, 168, 100, 1}, []byte{0x6c, 0x44, 0x2a, 0xd9, 0x71, 0xa6}, 19, 5, 7000),      // Reachable
		row([4]byte{192, 168, 100, 2}, make([]byte, 6), 19, 0, 44500),                                // Unreachable
		row([4]byte{192, 168, 100, 8}, []byte{0xa8, 0xb5, 0x7c, 0xfe, 0x2a, 0x5c}, 19, 4, 42500),     // Stale
		row([4]byte{192, 168, 100, 255}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, 19, 6, 1182400), // broadcast
	}
	b := make([]byte, 8)
	put32(b, uint32(len(rows)))
	for _, r := range rows {
		b = append(b, r...)
	}
	got := ParseIpNetTable2(b, func(uint32) string { return "Ethernet" })
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].MAC != "6c:44:2a:d9:71:a6" || got[0].Iface != "Ethernet" || *got[0].SeenMs != 7000 {
		t.Fatalf("%+v", got[0])
	}
	if got[1].IP != "192.168.100.8" || *got[1].SeenMs != 42500 {
		t.Fatalf("%+v", got[1])
	}
	if ParseIpNetTable2(b[:20], func(uint32) string { return "" }) != nil && len(ParseIpNetTable2(b[:20], func(uint32) string { return "" })) != 0 {
		t.Fatal("tabela cortada não deveria render linhas")
	}
}
