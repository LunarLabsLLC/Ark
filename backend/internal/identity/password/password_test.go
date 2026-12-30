package password

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	h := NewHasher()
	encoded, err := h.Hash(t.Context(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=1$") {
		t.Errorf("unexpected parameters in %q", encoded)
	}
	for value, want := range map[string]bool{"correct horse battery": true, "correct horse batterz": false, "": false} {
		if got, err := h.Verify(t.Context(), &encoded, value); err != nil || got != want {
			t.Errorf("verify %q = %v, %v; want %v", value, got, err, want)
		}
	}
	if again, _ := h.Hash(t.Context(), "correct horse battery"); again == encoded {
		t.Error("two hashes of one password are equal, so the salt is not random")
	}
}

func TestVerifyWithoutStoredHash(t *testing.T) {
	if ok, err := NewHasher().Verify(t.Context(), nil, ""); ok || err != nil {
		t.Errorf("got %v, %v; an account without a password must never match", ok, err)
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	h := NewHasher()
	right, err := h.Hash(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(right, "$")
	salt, key := parts[4], parts[5]
	for _, encoded := range []string{
		"", "plaintext", profile, profile + "$", profile + salt, profile + salt + "$", profile + "$" + key,
		"$argon2i$v=19$m=65536,t=3,p=1$" + salt + "$" + key, "$argon2id$v=16$m=65536,t=3,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=4294967295,t=3,p=1$" + salt + "$" + key, "$argon2id$v=19$m=65536,t=4294967295,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=65536,t=3,p=255$" + salt + "$" + key, "$argon2id$v=19$m=65536,t=3,p=0$" + salt + "$" + key,
		"$argon2id$v=19$m=65536,t=0,p=1$" + salt + "$" + key, "$argon2id$v=19$m=8,t=1,p=1$" + salt + "$" + key,
		profile + "AAAA$" + key, profile + salt + "AAAA$" + key, profile + salt + "$AAAA", profile + salt + "$" + key + "AAAA",
		profile + salt + "$" + strings.Repeat("A", 1<<20), right + "$", right + " ", " " + right, profile + salt + "$" + key[:len(key)-1] + "!",
	} {
		begun := time.Now()
		if ok, err := h.Verify(t.Context(), &encoded, "x"); ok || err == nil || time.Since(begun) > time.Second {
			t.Errorf("%.80q = %v, %v after %s", encoded, ok, err, time.Since(begun))
		}
	}
}

func TestHashingWaitsForASlot(t *testing.T) {
	h := &Hasher{slots: make(chan struct{}, 1)}
	h.slots <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hash(ctx, "x"); err == nil {
		t.Error("hash ran without a free slot")
	}
}
