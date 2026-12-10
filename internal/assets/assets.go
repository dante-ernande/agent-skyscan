// Package assets guarda os ícones do agente (bandeja e painel) e a tabela de fabricantes por MAC.
// Gerados por tools/gen_icons.py a partir do desenho e da tabela do app SkyScan.
package assets

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"embed"
	"strings"
	"sync"
)

//go:embed icon16.png icon20.png icon24.png icon32.png icon48.png icon64.png icon180.png oui.txt.gz menubar18.png menubar36.png
var files embed.FS

// IconSizes são os tamanhos de PNG disponíveis, do menor para o maior.
var IconSizes = []int{16, 20, 24, 32, 48, 64, 180}

// IconPNG devolve o menor ícone com pelo menos [px] pixels (ou o maior).
func IconPNG(px int) []byte {
	pick := IconSizes[len(IconSizes)-1]
	for _, s := range IconSizes {
		if s >= px {
			pick = s
			break
		}
	}
	b, _ := files.ReadFile("icon" + itoa(pick) + ".png")
	return b
}

// MenubarPNG devolve o ícone "template" da barra de menus do macOS (preto + transparência), em 1x e 2x.
func MenubarPNG() (x1, x2 []byte) {
	x1, _ = files.ReadFile("menubar18.png")
	x2, _ = files.ReadFile("menubar36.png")
	return x1, x2
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

var (
	ouiOnce sync.Once
	oui     map[string]string
)

// Vendor devolve o fabricante pelo prefixo do MAC ("6c:44:2a:…" → "Huawei…"), "" se não souber.
// MACs aleatórios (bit "localmente administrado") voltam como "MAC aleatório".
func Vendor(mac string) string {
	hex := strings.ToUpper(strings.NewReplacer(":", "", "-", "").Replace(mac))
	if len(hex) < 6 {
		return ""
	}
	if b := hex[1]; strings.IndexByte("2367ABEF", b) >= 0 {
		return "MAC aleatório"
	}
	ouiOnce.Do(loadOUI)
	return oui[hex[:6]]
}

func loadOUI() {
	oui = map[string]string{}
	raw, err := files.ReadFile("oui.txt.gz")
	if err != nil {
		return
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return
	}
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		prefix, name, ok := strings.Cut(sc.Text(), "\t")
		if ok && len(prefix) == 6 {
			oui[strings.ToUpper(prefix)] = name
		}
	}
}
