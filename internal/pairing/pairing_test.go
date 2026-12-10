package pairing

import (
	"errors"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPairAndCheck(t *testing.T) {
	s := open(t)
	code := s.NewCode()
	if len(code) != 6 {
		t.Fatalf("código %q", code)
	}
	token, _, err := s.Pair(code, "Galaxy A52s")
	if err != nil || len(token) != 64 {
		t.Fatalf("token %q err %v", token, err)
	}
	if name, ok := s.Check(token); !ok || name != "Galaxy A52s" {
		t.Fatalf("check: %q %v", name, ok)
	}
	if _, ok := s.Check("outro"); ok {
		t.Fatal("token desconhecido passou")
	}
	// o código só vale uma vez
	if _, _, err := s.Pair(code, "x"); !errors.Is(err, ErrNoCode) {
		t.Fatalf("código reaproveitado: %v", err)
	}
}

func TestPersistsHashOnly(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	token, _, _ := s.Pair(s.NewCode(), "A")
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID() != s.ID() {
		t.Fatal("ID mudou ao reabrir")
	}
	if _, ok := again.Check(token); !ok {
		t.Fatal("pareamento não sobreviveu")
	}
	if again.Clients()[0].TokenHash == token {
		t.Fatal("token guardado em texto puro")
	}
}

func TestLastSeenSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	token, _, _ := s.Pair(s.NewCode(), "A")
	s.Check(token) // 1ª consulta: grava na hora
	reopen := func() time.Time {
		again, _ := Open(dir)
		return again.Clients()[0].LastSeen
	}
	if !reopen().Equal(now) {
		t.Fatalf("1ª consulta não gravada: %v", reopen())
	}
	now = now.Add(2 * time.Minute)
	s.Check(token) // 2 min depois: só na memória
	if reopen().Equal(now) {
		t.Fatal("gravou antes de 10 min")
	}
	if err := s.Flush(); err != nil || !reopen().Equal(now) {
		t.Fatalf("Flush não gravou: %v %v", err, reopen())
	}
}

func TestWrongCodeLocks(t *testing.T) {
	s := open(t)
	code := s.NewCode()
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for i := 1; i < MaxAttempts; i++ {
		_, left, err := s.Pair(wrong, "x")
		if !errors.Is(err, ErrBadCode) || left != MaxAttempts-i {
			t.Fatalf("tentativa %d: left %d err %v", i, left, err)
		}
	}
	if _, _, err := s.Pair(wrong, "x"); !errors.Is(err, ErrLocked) {
		t.Fatalf("deveria travar: %v", err)
	}
	if _, _, err := s.Pair(code, "x"); !errors.Is(err, ErrNoCode) {
		t.Fatalf("código certo depois de travado: %v", err)
	}
}

func TestCodeExpires(t *testing.T) {
	s := open(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	code := s.NewCode()
	now = now.Add(CodeTTL + time.Second)
	if _, _, err := s.Pair(code, "x"); !errors.Is(err, ErrNoCode) {
		t.Fatalf("código vencido aceito: %v", err)
	}
}

func TestForget(t *testing.T) {
	s := open(t)
	a, _, _ := s.Pair(s.NewCode(), "A")
	b, _, _ := s.Pair(s.NewCode(), "B")
	if err := s.Forget(a); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Check(a); ok {
		t.Fatal("A continua pareado")
	}
	if _, ok := s.Check(b); !ok {
		t.Fatal("B foi junto")
	}
	if err := s.Forget(a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esquecer de novo: %v", err)
	}
	_ = s.ForgetAll()
	if len(s.Clients()) != 0 {
		t.Fatal("ForgetAll não limpou")
	}
}
