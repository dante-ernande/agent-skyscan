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
