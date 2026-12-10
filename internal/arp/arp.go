// Package arp lê a tabela ARP do sistema (IP → MAC dos vizinhos na rede local).
//
// Cada sistema tem um formato:
//   - Windows: GetIpNetTable2 (iphlpapi), com estado e tempo desde a última confirmação; a reserva é
//     "arp -a" (traduzida conforme o idioma; só IP e MAC são lidos).
//   - Linux: "ip -4 -s neigh" (com tempo); a reserva é /proc/net/arp.
//   - macOS e outros Unix: "arp -an" (sem tempo).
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
	Iface string `json:"iface"` // nome da interface (no "arp -a" do Windows, o IP dela)
	// SeenMs: milissegundos desde a última vez que o vizinho confirmou estar na rede (respondeu ARP).
	// nil quando o sistema não informa (macOS, /proc/net/arp): o app então não o trata como online.
	SeenMs *int64 `json:"seenMs,omitempty"`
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
	addSeen(out, ipText, macText, iface, nil)
}

func addSeen(out map[string]Entry, ipText, macText, iface string, seenMs *int64) {
	ip, err := netip.ParseAddr(ipText)
	if err != nil {
		return
	}
	mac := NormalizeMAC(macText)
	if !usable(ip, mac) {
		return
	}
	out[ip.String()] = Entry{IP: ip.String(), MAC: mac, Iface: iface, SeenMs: seenMs}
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

var neighRow = regexp.MustCompile(`^(\d+\.\d+\.\d+\.\d+) dev (\S+) lladdr ([0-9a-fA-F:]+)\b.*?\bused \d+/(\d+)/\d+.*\b(REACHABLE|STALE|DELAY|PROBE|PERMANENT|NOARP)\s*$`)

// ParseIPNeigh lê "ip -4 -s neigh show" do Linux:
// "192.168.1.1 dev wlan0 lladdr 6c:44:2a:d9:71:a6 used 30/12/5 probes 1 REACHABLE".
// O 2º número de "used" é há quantos segundos o vizinho foi confirmado. FAILED/INCOMPLETE ficam de fora.
func ParseIPNeigh(text string) []Entry {
	out := map[string]Entry{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		m := neighRow.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		var seen *int64
		if m[5] != "PERMANENT" && m[5] != "NOARP" {
			sec, _ := strconv.ParseInt(m[4], 10, 64)
			ms := sec * 1000
			seen = &ms
		}
		addSeen(out, m[1], m[3], m[2], seen)
	}
	return sorted(out)
}

// Estados do vizinho no Windows (NL_NEIGHBOR_STATE).
const (
	winUnreachable = 0
	winIncomplete  = 1
	winPermanent   = 6
	winRowSize     = 88 // sizeof(MIB_IPNET_ROW2) em 32 e 64 bits
)

// ParseIpNetTable2 lê a memória de um MIB_IPNET_TABLE2 (GetIpNetTable2): NumEntries (4 bytes) + 4 de
// alinhamento + linhas de 88 bytes. Em cada linha: família (0), IPv4 (4..8), índice da interface (28),
// MAC (40..), tamanho do MAC (72), estado (76) e ReachabilityTime (84), que nos estados Reachable/Stale/
// Delay/Probe é o tempo em ms desde a última confirmação. [ifName] traduz o índice em nome.
func ParseIpNetTable2(b []byte, ifName func(uint32) string) []Entry {
	out := map[string]Entry{}
	if len(b) < 8 {
		return nil
	}
	n := int(le32(b[0:]))
	for i := 0; i < n; i++ {
		start := 8 + i*winRowSize
		if start+winRowSize > len(b) {
			break
		}
		row := b[start : start+winRowSize]
		if le16(row[0:]) != 2 { // AF_INET
			continue
		}
		state := le32(row[76:])
		macLen := int(le32(row[72:]))
		if state == winUnreachable || state == winIncomplete || macLen != 6 {
			continue
		}
		ip := netip.AddrFrom4([4]byte(row[4:8]))
		mac := fmt.Sprintf("%x:%x:%x:%x:%x:%x", row[40], row[41], row[42], row[43], row[44], row[45])
		var seen *int64
		if state != winPermanent {
			ms := int64(le32(row[84:]))
			seen = &ms
		}
		addSeen(out, ip.String(), mac, ifName(le32(row[28:])), seen)
	}
	return sorted(out)
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
