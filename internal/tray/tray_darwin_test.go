//go:build darwin && cgo

package tray

import "testing"

func TestMenuSpec(t *testing.T) {
	got := menuSpec([]Item{{Label: "SkyScan", Disabled: true}, {}, {Label: "Abrir\tpainel"}})
	want := "0\td\tSkyScan\n1\ts\t\n2\t-\tAbrir painel\n"
	if got != want {
		t.Fatalf("%q", got)
	}
}
