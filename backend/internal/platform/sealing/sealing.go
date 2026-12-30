package sealing

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

var ErrUnreadable = errors.New("sealed with another key or for another row")

type Vault struct {
	aead cipher.AEAD
}

func New(key secret.Secret) (*Vault, error) {
	derived, err := hkdf.Key(sha256.New, []byte(key.Reveal()), nil, "ark/sealed-columns/v1", 32)
	if err != nil {
		return nil, fault.Wrap("derive the sealing key", err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, fault.Wrap("derive the sealing key", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fault.Wrap("derive the sealing key", err)
	}
	return &Vault{aead: aead}, nil
}

type Place struct {
	Table  string
	Column string
	Row    string
}

func (p Place) bytes() []byte {
	return []byte(p.Table + "." + p.Column + "/" + p.Row)
}

func (v *Vault) Seal(place Place, value secret.Secret) []byte {
	return v.aead.Seal(nil, nil, []byte(value.Reveal()), place.bytes())
}

func (v *Vault) Open(place Place, sealed []byte) (secret.Secret, error) {
	plain, err := v.aead.Open(nil, nil, sealed, place.bytes())
	if err != nil {
		return secret.Secret{}, ErrUnreadable
	}
	return secret.New(string(plain)), nil
}

const keyCheck = "the key of this instance"

func (v *Vault) Check(ctx context.Context, pool *pgxpool.Pool) error {
	var instance string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM instance`).Scan(&instance); err != nil {
		return fault.Wrap("read the instance", err)
	}
	place := Place{"instance", "sealed_key_check", instance}
	if _, err := pool.Exec(ctx, `UPDATE instance SET sealed_key_check = $1 WHERE sealed_key_check IS NULL`, v.Seal(place, secret.New(keyCheck))); err != nil {
		return fault.Wrap("record the key check", err)
	}
	var sealed []byte
	if err := pool.QueryRow(ctx, `SELECT sealed_key_check FROM instance`).Scan(&sealed); err != nil {
		return fault.Wrap("read the key check", err)
	}
	if opened, err := v.Open(place, sealed); err != nil || opened.Reveal() != keyCheck {
		return fault.New("ARK_SECRET_KEY_FILE has another key than the one that sealed the secrets of this database")
	}
	return nil
}
