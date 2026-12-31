package agentapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const tokenPrefix = "arkm_"

type Pin [sha256.Size]byte

func PinOf(publicKeyInfo []byte) Pin { return sha256.Sum256(publicKeyInfo) }

func PinOfKey(public any) (Pin, error) {
	info, err := x509.MarshalPKIXPublicKey(public)
	return PinOf(info), err
}

func (p Pin) String() string {
	digits := hex.EncodeToString(p[:])
	groups := make([]string, 0, len(digits)/4)
	for ; digits != ""; digits = digits[4:] {
		groups = append(groups, digits[:4])
	}
	return strings.Join(groups, " ")
}

func ReadPin(typed string) (pin Pin, ok bool) {
	digits := strings.NewReplacer(" ", "", ":", "", "\t", "", "\n", "").Replace(strings.ToLower(typed))
	raw, err := hex.DecodeString(digits)
	if err != nil || len(raw) != len(pin) {
		return Pin{}, false
	}
	return Pin(raw), true
}

type Token struct {
	Authority Pin
	Agent     string
	Secret    string
}

func (t Token) Text() (string, error) {
	id, err := uuid.Parse(t.Agent)
	if err != nil {
		return "", errors.New("the token has no machine")
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(append(t.Authority[:], id[:]...)) + "_" + t.Secret, nil
}

func ReadToken(typed string) (Token, error) {
	notOne := errors.New("this is not a token of Ark, copy all of it")
	rest, found := strings.CutPrefix(strings.TrimSpace(typed), tokenPrefix)
	const head = 64
	if !found || len(rest) < head+2 || rest[head] != '_' {
		return Token{}, notOne
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest[:head])
	if err != nil {
		return Token{}, notOne
	}
	id, err := uuid.FromBytes(raw[len(Pin{}):])
	if err != nil {
		return Token{}, notOne
	}
	return Token{Authority: Pin(raw[:len(Pin{})]), Agent: id.String(), Secret: rest[head+1:]}, nil
}

func LooksLikeToken(typed string) bool { return strings.Contains(typed, tokenPrefix) }

func Random() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}
