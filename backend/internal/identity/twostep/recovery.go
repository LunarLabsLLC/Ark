package twostep

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	recoveryCodes     = 10
	recoveryCodeBytes = 10
)

var (
	alphabet = base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)
	typed    = strings.NewReplacer(" ", "", "-", "", "o", "0", "i", "1", "l", "1")
)

func FirstRecoveryCodes(ctx context.Context, tx pgx.Tx, a account.Account) ([]string, error) {
	if a.UsesTwoStep {
		return []string{}, nil
	}
	return newRecoveryCodes(ctx, tx, a)
}

func newRecoveryCodes(ctx context.Context, tx pgx.Tx, a account.Account) ([]string, error) {
	codes, hashes := make([]string, recoveryCodes), make([][]byte, recoveryCodes)
	for i := range codes {
		raw := make([]byte, recoveryCodeBytes)
		rand.Read(raw)
		code := alphabet.EncodeToString(raw)
		codes[i], hashes[i] = strings.Join([]string{code[:4], code[4:8], code[8:12], code[12:]}, "-"), token.Hash(code)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, a.ID); err != nil {
		return nil, fault.Wrap("replace the recovery codes", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO recovery_codes (user_id, code_hash) SELECT $1, unnest($2::bytea[])`, a.ID, hashes); err != nil {
		return nil, fault.Wrap("save the recovery codes", err)
	}
	return codes, nil
}

func EndRecoveryCodesOfOneStep(ctx context.Context, tx pgx.Tx, a account.Account) error {
	_, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1 AND NOT uses_two_step($1)`, a.ID)
	return fault.Wrap("delete the recovery codes", err)
}

func (s *Store) ReplaceRecoveryCodes(ctx context.Context, principal authz.Principal) (codes []string, err error) {
	err = account.EditSignIn(ctx, s.pool, principal, s.passkeyHost, "recovery_codes.create", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		if !a.UsesTwoStep {
			return nil, problem.Conflict("two_step_off", "Add a passkey or an authenticator app first.")
		}
		var err error
		codes, err = newRecoveryCodes(ctx, tx, a)
		return nil, err
	})
	return codes, err
}

func useRecoveryCode(ctx context.Context, tx pgx.Tx, userID, code string) (refusal, err error) {
	used, err := tx.Exec(ctx, `UPDATE recovery_codes SET used_at = now() WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL`,
		userID, token.Hash(typed.Replace(strings.ToLower(code))))
	if err != nil {
		return nil, fault.Wrap("use the recovery code", err)
	}
	if used.RowsAffected() == 0 {
		return InvalidCode(), nil
	}
	return nil, nil
}
