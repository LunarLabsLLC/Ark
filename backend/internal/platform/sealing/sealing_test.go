package sealing

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func vault(t *testing.T, key string) *Vault {
	t.Helper()
	v, err := New(secret.New(key))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSealedSecrets(t *testing.T) {
	t.Parallel()
	first, second := strings.Repeat("a", 32), strings.Repeat("b", 32)
	v, value := vault(t, first), secret.New("the secret")
	place := Place{Table: "providers", Column: "sealed_secret", Row: "one"}
	sealed := v.Seal(place, value)
	if bytes.Contains(sealed, []byte("the secret")) || bytes.Equal(sealed, v.Seal(place, value)) {
		t.Error("sealing leaks or repeats")
	}
	if got, err := vault(t, first).Open(place, sealed); err != nil || got.Reveal() != "the secret" {
		t.Errorf("open = %q %v", got.Reveal(), err)
	}
	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		if _, err := v.Open(place, changed); !errors.Is(err, ErrUnreadable) {
			t.Errorf("opened with byte %d changed: %v", i, err)
		}
	}
	for name, attempt := range map[string]func() (secret.Secret, error){
		"another row": func() (secret.Secret, error) {
			return v.Open(Place{Table: "providers", Column: "sealed_secret", Row: "two"}, sealed)
		},
		"another column": func() (secret.Secret, error) {
			return v.Open(Place{Table: "providers", Column: "sealed_key", Row: "one"}, sealed)
		},
		"another table": func() (secret.Secret, error) {
			return v.Open(Place{Table: "apps", Column: "sealed_secret", Row: "one"}, sealed)
		},
		"another key": func() (secret.Secret, error) { return vault(t, second).Open(place, sealed) },
		"a part":      func() (secret.Secret, error) { return v.Open(place, sealed[:len(sealed)-1]) },
		"nothing":     func() (secret.Secret, error) { return v.Open(place, nil) },
	} {
		if got, err := attempt(); !errors.Is(err, ErrUnreadable) || got.Reveal() != "" {
			t.Errorf("%s = %q %v", name, got.Reveal(), err)
		}
	}
}
