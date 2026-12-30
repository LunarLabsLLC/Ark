package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	MinLength = 12
	MaxLength = 256

	memoryKiB = 64 * 1024
	passes    = 3
	lanes     = 1
	keyLength = 32
	saltBytes = 16
)

type Hasher struct {
	slots chan struct{}
	dummy string
}

func NewHasher() *Hasher {
	h := &Hasher{slots: make(chan struct{}, max(2, runtime.GOMAXPROCS(0)/2))}
	h.dummy = encode("", salt())
	return h
}

func Acceptable(value string) bool {
	n := utf8.RuneCountInString(value)
	return n >= MinLength && len(value) <= MaxLength
}

func (h *Hasher) Hash(ctx context.Context, value string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()
	return encode(value, salt()), nil
}

func (h *Hasher) Verify(ctx context.Context, encoded *string, value string) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()
	if encoded == nil {
		_, _ = verify(h.dummy, value)
		return false, nil
	}
	return verify(*encoded, value)
}

func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hasher) release() { <-h.slots }

func salt() []byte {
	b := make([]byte, saltBytes)
	rand.Read(b)
	return b
}

var profile = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, memoryKiB, passes, lanes)

func derive(value string, salt []byte) []byte {
	return argon2.IDKey([]byte(value), salt, passes, memoryKiB, lanes, keyLength)
}

func encode(value string, salt []byte) string {
	b64 := base64.RawStdEncoding.EncodeToString
	return profile + b64(salt) + "$" + b64(derive(value, salt))
}

var errFormat = errors.New("stored password hash has an unknown format")

func verify(encoded, value string) (bool, error) {
	stored, known := strings.CutPrefix(encoded, profile)
	storedSalt, storedKey, _ := strings.Cut(stored, "$")
	salt, saltErr := base64.RawStdEncoding.DecodeString(storedSalt)
	want, keyErr := base64.RawStdEncoding.DecodeString(storedKey)
	if !known || saltErr != nil || keyErr != nil || len(salt) != saltBytes || len(want) != keyLength {
		return false, errFormat
	}
	return subtle.ConstantTimeCompare(derive(value, salt), want) == 1, nil
}
