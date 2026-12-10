// Package lan descobre as interfaces de rede local do PC e "acorda" a tabela ARP:
// a tabela só guarda quem conversou com o PC há pouco, então antes de lê-la o agente
// manda um datagrama UDP para cada IP da sub-rede, o que obriga o sistema a resolver o MAC.
package lan

import (
	"context"
	"net"
	"net/netip"
	"time"
)

// Iface é uma interface IPv4 do próprio PC (o PC não aparece na própria tabela ARP).
type Iface struct {
	Name   string `json:"iface"`
	IP     string `json:"ip"`
	Prefix int    `json:"prefix"`
	MAC    string `json:"mac"`
}

// Local lista as interfaces ligadas com IPv4 privado (casa/escritório), sem loopback.
func Local() []Iface {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Iface
	for _, it := range ifs {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 || len(it.HardwareAddr) != 6 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			pfx, err := netip.ParsePrefix(a.String())
			if err != nil || !pfx.Addr().Is4() || !pfx.Addr().IsPrivate() {
				continue
			}
			out = append(out, Iface{Name: it.Name, IP: pfx.Addr().String(), Prefix: pfx.Bits(), MAC: it.HardwareAddr.String()})
		}
	}
	return out
}

// MaxHosts limita a varredura: redes maiores que /22 são varridas só no /24 do próprio IP.
const MaxHosts = 1024

// Targets devolve os IPs a acordar numa interface: a sub-rede inteira (sem rede, broadcast
// e o próprio IP), ou só o /24 do IP quando a sub-rede passa de [MaxHosts].
func Targets(ip string, prefix int) []netip.Addr {
	self, err := netip.ParseAddr(ip)
	if err != nil || !self.Is4() || prefix < 0 || prefix > 30 {
		return nil
	}
	if 1<<(32-prefix) > MaxHosts {
		prefix = 24
	}
	pfx := netip.PrefixFrom(self, prefix).Masked()
	var out []netip.Addr
	first := pfx.Addr().Next()
	for a := first; pfx.Contains(a); a = a.Next() {
		if !pfx.Contains(a.Next()) { // último = broadcast
			break
		}
		if a != self {
			out = append(out, a)
		}
	}
	return out
}

// Wake manda 1 byte UDP (porta 9, "discard") para cada alvo e espera [settle] para as
// respostas ARP chegarem. Não precisa de privilégio de administrador (ao contrário do ping).
// Um socket só: no Windows, um socket "conectado" por alvo trava ~2 s em cada IP sem dono
// (a rede /24 levava 4 s); com WriteTo num socket só leva ~0,1 s.
func Wake(ctx context.Context, targets []netip.Addr, settle time.Duration) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		_, _ = conn.WriteToUDPAddrPort([]byte{0}, netip.AddrPortFrom(t, 9))
	}
	select {
	case <-ctx.Done():
	case <-time.After(settle):
	}
}
