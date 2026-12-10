// Package arp lê a tabela ARP do sistema (IP → MAC dos vizinhos na rede local).
//
// Cada sistema tem um formato:
//   - Windows: saída de "arp -a" (traduzida conforme o idioma; só IP e MAC são lidos).
//   - macOS e outros Unix: saída de "arp -an".
//   - Linux: arquivo /proc/net/arp.
//
// Os parsers são funções puras, testadas com saídas reais.
package arp

import (
	"bufio"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Entry é um vizinho da tabela ARP.
type Entry struct {
	IP    string `json:"ip"`
	MAC   string `json:"mac"`   // minúsculo, separado por ":", 2 dígitos por byte
	Iface string `json:"iface"` // nome (Linux/macOS) ou IP da interface (Windows)
}

// NormalizeMAC aceita "a8-b5-7c-fe-2a-5c", "A8:B5:7C:FE:2A:5C" ou "a8:b5:7c:fe:2a:5" (macOS
// omite o zero à esquerda) e devolve "a8:b5:7c:fe:2a:05". Devolve "" se não for um MAC.
func NormalizeMAC(s string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool { return r == ':' || r == '-' })
	if len(parts) != 6 {
		return ""
	}
	out := make([]string, 6)
	for i, p := range parts {
		if len(p) == 0 || len(p) > 2 {
			return ""
		}
		v, err := strconv.ParseUint(p, 16, 8)
		if err != nil {
			return ""
		}
		out[i] = fmt.Sprintf("%02x", v)
	}
	return strings.Join(out, ":")
}

// usable descarta o que não é um aparelho: MAC zerado, broadcast/multicast (bit 0 do 1º byte)
// e IPs multicast/broadcast.
func usable(ip netip.Addr, mac string) bool {
	if mac == "" || mac == "00:00:00:00:00:00" {
		return false
	}
	first, _ := strconv.ParseUint(mac[:2], 16, 8)
	if first&1 == 1 {
		return false
	}
	return ip.Is4() && !ip.IsMulticast() && ip != netip.AddrFrom4([4]byte{255, 255, 255, 255})
}

func add(out map[string]Entry, ipText, macText, iface string) {
	ip, err := netip.ParseAddr(ipText)
	if err != nil {
		return
	}
	mac := NormalizeMAC(macText)
	if !usable(ip, mac) {
		return
	}
	out[ip.String()] = Entry{IP: ip.String(), MAC: mac, Iface: iface}
}

func sorted(m map[string]Entry) []Entry {
	list := make([]Entry, 0, len(m))
	for _, e := range m {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool {
		a, _ := netip.ParseAddr(list[i].IP)
		b, _ := netip.ParseAddr(list[j].IP)
		return a.Less(b)
	})
	return list
}

var (
	winIface = regexp.MustCompile(`^\S.*?:\s*(\d+\.\d+\.\d+\.\d+)\s+---`)
	winRow   = regexp.MustCompile(`^\s+(\d+\.\d+\.\d+\.\d+)\s+([0-9a-fA-F]{2}(?:-[0-9a-fA-F]{2}){5})\s`)
)

// ParseWindows lê "arp -a". Cabeçalho de bloco: "Interface: 192.168.0.10 --- 0x14"
// (o rótulo muda com o idioma); linhas: "  192.168.0.1   6c-44-2a-d9-71-a6   dinâmico".
func ParseWindows(text string) []Entry {
	out := map[string]Entry{}
	iface := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if m := winIface.FindStringSubmatch(line); m != nil {
			iface = m[1]
			continue
		}
		if m := winRow.FindStringSubmatch(line + " "); m != nil {
			add(out, m[1], m[2], iface)
		}
	}
	return sorted(out)
}

var bsdRow = regexp.MustCompile(`\((\d+\.\d+\.\d+\.\d+)\) at ([0-9a-fA-F:]+) on (\S+)`)

// ParseBSD lê "arp -an" do macOS/BSD: "? (192.168.0.1) at 6c:44:2a:d9:71:a6 on en0 ifscope [ethernet]".
// Linhas "(incomplete)" não casam e ficam de fora.
func ParseBSD(text string) []Entry {
	out := map[string]Entry{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		if m := bsdRow.FindStringSubmatch(sc.Text()); m != nil {
			add(out, m[1], m[2], m[3])
		}
	}
	return sorted(out)
}

// ParseLinuxProc lê /proc/net/arp. Flags 0x0 = ainda sem resposta (incompleto).
func ParseLinuxProc(text string) []Entry {
	out := map[string]Entry{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 6 || f[0] == "IP" {
			continue
		}
		flags, err := strconv.ParseUint(strings.TrimPrefix(f[2], "0x"), 16, 32)
		if err != nil || flags&0x2 == 0 {
			continue
		}
		add(out, f[0], f[3], f[5])
	}
	return sorted(out)
}
