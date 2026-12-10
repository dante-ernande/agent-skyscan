package lan

import "testing"

func TestTargets24(t *testing.T) {
	got := Targets("192.168.100.65", 24)
	if len(got) != 253 {
		t.Fatalf("queria 253 alvos (254 menos o próprio), veio %d", len(got))
	}
	if got[0].String() != "192.168.100.1" || got[len(got)-1].String() != "192.168.100.254" {
		t.Fatalf("faixa errada: %v … %v", got[0], got[len(got)-1])
	}
	for _, a := range got {
		if a.String() == "192.168.100.65" {
			t.Fatal("o próprio IP não deve ser alvo")
		}
	}
}

func TestTargetsSmall(t *testing.T) {
	got := Targets("10.0.0.2", 30)
	if len(got) != 1 || got[0].String() != "10.0.0.1" {
		t.Fatalf("got %v", got)
	}
}

func TestTargetsLargeFallsBackTo24(t *testing.T) {
	got := Targets("10.1.2.3", 8)
	if len(got) != 253 || got[0].String() != "10.1.2.1" {
		t.Fatalf("rede /8 deveria virar o /24 do IP; veio %d alvos a partir de %v", len(got), got[0])
	}
	if n := len(Targets("172.16.5.9", 22)); n != 1021 {
		t.Fatalf("/22 tem 1022 hosts, menos o próprio = 1021; veio %d", n)
	}
}

func TestTargetsInvalid(t *testing.T) {
	if Targets("nope", 24) != nil || Targets("10.0.0.1", 31) != nil {
		t.Fatal("entrada inválida deveria dar nil")
	}
}
