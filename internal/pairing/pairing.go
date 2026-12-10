// Package pairing guarda os celulares pareados e o código de 6 dígitos que o PC mostra.
//
// Fluxo: o agente mostra um código; o app manda o código e recebe um token aleatório,
// que guarda e usa em todo pedido. O agente guarda só o SHA-256 do token.
// O código vale [CodeTTL] e cai depois de [MaxAttempts] erros (evita tentar os 10^6 números).
package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	CodeTTL     = 10 * time.Minute
	MaxAttempts = 5
)

var (
	ErrNoCode   = errors.New("nenhum código ativo")
	ErrBadCode  = errors.New("código errado")
	ErrLocked   = errors.New("código cancelado por tentativas erradas")
	ErrNotFound = errors.New("cliente não pareado")
)

// Client é um celular pareado.
type Client struct {
	// ID só existe nas respostas locais (painel): os 12 primeiros caracteres do hash. Não vai para o disco.
	ID        string    `json:"id,omitempty"`
	Name      string    `json:"name"`
	TokenHash string    `json:"tokenHash,omitempty"`
	Paired    time.Time `json:"paired"`
	LastSeen  time.Time `json:"lastSeen,omitempty"`
}

type file struct {
	ID      string   `json:"id"`
	Clients []Client `json:"clients"`
}

// Store mantém o arquivo de configuração (config.json) e o código ativo, em memória.
type Store struct {
	mu       sync.Mutex
	path     string
	data     file
	code     string
	codeEnd  time.Time
	attempts int
	now      func() time.Time
	// seenSaved: última vez que "visto agora" foi gravado; grava no máximo a cada [seenSaveEvery].
	seenSaved time.Time
	seenDirty bool
}

// seenSaveEvery limita a gravação da última consulta (cada scan do app consulta o agente).
const seenSaveEvery = 10 * time.Minute

// Open lê (ou cria) o arquivo em [dir]/config.json.
func Open(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "config.json"), now: time.Now}
	raw, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("config.json inválido: %w", err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	if s.data.ID == "" {
		s.data.ID = randomHex(8)
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// ID identifica este agente (estável entre execuções; o app usa para reconhecê-lo se o IP mudar).
func (s *Store) ID() string { return s.data.ID }

// Clients devolve uma cópia da lista de pareados.
func (s *Store) Clients() []Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Client(nil), s.data.Clients...)
}

// NewCode gera um código novo e cancela o anterior.
func (s *Store) NewCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	s.code = fmt.Sprintf("%06d", n.Int64())
	s.codeEnd = s.now().Add(CodeTTL)
	s.attempts = 0
	return s.code
}

// ActiveCode devolve o código de pareamento ainda válido (e quando vence), ou "" se não houver.
func (s *Store) ActiveCode() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || !s.now().Before(s.codeEnd) {
		return "", time.Time{}
	}
	return s.code, s.codeEnd
}

// ClientID é o identificador de um pareado no painel (prefixo do hash do token; não revela o token).
func ClientID(tokenHash string) string {
	if len(tokenHash) < 12 {
		return tokenHash
	}
	return tokenHash[:12]
}

// ForgetID remove o pareado com esse [ClientID] e devolve o nome dele.
func (s *Store) ForgetID(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.data.Clients {
		if len(id) >= 12 && ClientID(c.TokenHash) == id {
			s.data.Clients = append(s.data.Clients[:i], s.data.Clients[i+1:]...)
			return c.Name, s.save()
		}
	}
	return "", ErrNotFound
}

// Pair troca o código por um token novo. [left] = tentativas restantes quando o código está errado.
func (s *Store) Pair(code, client string) (token string, left int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || s.now().After(s.codeEnd) {
		s.code = ""
		return "", 0, ErrNoCode
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(s.code)) != 1 {
		s.attempts++
		if s.attempts >= MaxAttempts {
			s.code = ""
			return "", 0, ErrLocked
		}
		return "", MaxAttempts - s.attempts, ErrBadCode
	}
	s.code = "" // um código, um pareamento
	token = randomHex(32)
	if client == "" {
		client = "Celular"
	}
	if len(client) > 60 {
		client = client[:60]
	}
	s.data.Clients = append(s.data.Clients, Client{Name: client, TokenHash: hash(token), Paired: s.now()})
	if err := s.save(); err != nil {
		return "", 0, err
	}
	return token, 0, nil
}

// Check devolve o nome do cliente dono do token e marca "visto agora" (grava no disco no máximo a cada
// 10 min; o resto fica para [Flush], ao encerrar).
func (s *Store) Check(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	h := []byte(hash(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Clients {
		if subtle.ConstantTimeCompare(h, []byte(s.data.Clients[i].TokenHash)) == 1 {
			now := s.now()
			s.data.Clients[i].LastSeen = now
			s.seenDirty = true
			if now.Sub(s.seenSaved) >= seenSaveEvery && s.save() == nil {
				s.seenSaved, s.seenDirty = now, false
			}
			return s.data.Clients[i].Name, true
		}
	}
	return "", false
}

// Forget remove o cliente dono do token.
func (s *Store) Forget(token string) error {
	h := hash(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.data.Clients {
		if subtle.ConstantTimeCompare([]byte(h), []byte(c.TokenHash)) == 1 {
			s.data.Clients = append(s.data.Clients[:i], s.data.Clients[i+1:]...)
			return s.save()
		}
	}
	return ErrNotFound
}

// Flush grava a última consulta que ainda não foi para o disco (ao encerrar o agente).
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.seenDirty {
		return nil
	}
	s.seenDirty = false
	return s.save()
}

// ForgetAll remove todos os pareados (comando "skyscan-agent esquecer").
func (s *Store) ForgetAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Clients = nil
	return s.save()
}

// save grava de forma atômica (arquivo temporário + rename), só para o usuário (0600).
func (s *Store) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(s.data, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
