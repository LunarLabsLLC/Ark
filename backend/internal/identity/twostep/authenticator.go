package twostep

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	period          = 30 * time.Second
	setupLifetime   = 10 * time.Minute
	pictureSize     = 400
	freeFailures    = 5
	firstWait       = 30 * time.Second
	longestWait     = 24 * time.Hour
	mostDoublings   = 12
	secondsInPeriod = int64(period / time.Second)
)

type Setup struct {
	Secret    string    `json:"secret"`
	URI       string    `json:"uri"`
	Picture   string    `json:"qr_code"`
	ExpiresAt time.Time `json:"expires_at"`
}

func ofApp(appID string) sealing.Place {
	return sealing.Place{Table: "authenticator_apps", Column: "sealed_secret", Row: appID}
}

func ofSetup(sessionID string) sealing.Place {
	return sealing.Place{Table: "sign_in_method_setups", Column: "sealed_secret", Row: sessionID}
}

func (s *Store) StartApp(ctx context.Context, principal authz.Principal) (setup Setup, err error) {
	err = account.Edit(ctx, s.pool, principal, "authenticator_app.start", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		key, err := totp.Generate(totp.GenerateOpts{Issuer: s.issuer, AccountName: a.Email})
		if err != nil {
			return nil, fault.Wrap("make the secret of an authenticator app", err)
		}
		drawn, err := key.Image(pictureSize, pictureSize)
		if err != nil {
			return nil, fault.Wrap("draw the secret of an authenticator app", err)
		}
		var picture bytes.Buffer
		if err := png.Encode(&picture, drawn); err != nil {
			return nil, fault.Wrap("draw the secret of an authenticator app", err)
		}
		setup = Setup{
			Secret: key.Secret(), URI: key.URL(), ExpiresAt: time.Now().Add(setupLifetime),
			Picture: "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture.Bytes()),
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO sign_in_method_setups (session_id, method, sealed_secret, expires_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (session_id, method) DO UPDATE SET sealed_secret = EXCLUDED.sealed_secret, expires_at = EXCLUDED.expires_at`,
			principal.SessionID, AuthenticatorApp, s.vault.Seal(ofSetup(principal.SessionID), secret.New(key.Secret())), setup.ExpiresAt)
		return nil, fault.Wrap("keep the set-up of an authenticator app", err)
	})
	return setup, err
}

func (s *Store) ConfirmApp(ctx context.Context, principal authz.Principal, code secret.Secret) (codes []string, err error) {
	err = account.EditSignIn(ctx, s.pool, principal, s.passkeyHost, "authenticator_app.add", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		var sealed []byte
		err := tx.QueryRow(ctx, `SELECT sealed_secret FROM sign_in_method_setups WHERE session_id = $1 AND method = $2 AND expires_at > clock_timestamp()`,
			principal.SessionID, AuthenticatorApp).Scan(&sealed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, SetupStopped()
		}
		if err != nil {
			return nil, fault.Wrap("read the set-up of an authenticator app", err)
		}
		key, err := s.vault.Open(ofSetup(principal.SessionID), sealed)
		if err != nil {
			return nil, fault.Wrap("open the set-up of an authenticator app", err)
		}
		step, right := match(key.Reveal(), code.Reveal(), 0, time.Now())
		if !right {
			return nil, problem.FailedProof("code", "did not work")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sign_in_method_setups WHERE session_id = $1 AND method = $2`, principal.SessionID, AuthenticatorApp); err != nil {
			return nil, fault.Wrap("end the set-up of an authenticator app", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM authenticator_apps WHERE user_id = $1`, a.ID); err != nil {
			return nil, fault.Wrap("replace the authenticator app", err)
		}
		id := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO authenticator_apps (user_id, id, sealed_secret, last_step) VALUES ($1, $2, $3, $4)`,
			a.ID, id, s.vault.Seal(ofApp(id), key), step); err != nil {
			return nil, fault.Wrap("save the authenticator app", err)
		}
		codes, err = FirstRecoveryCodes(ctx, tx, a)
		return nil, err
	})
	return codes, err
}

func (s *Store) RemoveApp(ctx context.Context, principal authz.Principal) error {
	return account.EditSignIn(ctx, s.pool, principal, s.passkeyHost, "authenticator_app.remove", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		removed, err := tx.Exec(ctx, `DELETE FROM authenticator_apps WHERE user_id = $1`, a.ID)
		if err != nil {
			return nil, fault.Wrap("remove the authenticator app", err)
		}
		if removed.RowsAffected() == 0 {
			return nil, problem.NotFound("authenticator app")
		}
		return nil, EndRecoveryCodesOfOneStep(ctx, tx, a)
	})
}

func (s *Store) Check(ctx context.Context, tx pgx.Tx, userID, method string, code secret.Secret) (refusal, err error) {
	switch method {
	case RecoveryCode:
		return useRecoveryCode(ctx, tx, userID, code.Reveal())
	case AuthenticatorApp:
	default:
		return problem.InvalidField("method", "must be authenticator_app or recovery_code"), nil
	}
	var id string
	var sealed []byte
	var last int64
	var failures int
	var blocked *time.Time
	err = tx.QueryRow(ctx, `SELECT id::text, sealed_secret, last_step, failures, blocked_until FROM authenticator_apps WHERE user_id = $1 FOR UPDATE`, userID).
		Scan(&id, &sealed, &last, &failures, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return InvalidCode(), nil
	}
	if err != nil {
		return nil, fault.Wrap("read the authenticator app", err)
	}
	now := time.Now()
	if blocked != nil && now.Before(*blocked) {
		return problem.TooMany(blocked.Sub(now)), nil
	}
	key, err := s.vault.Open(ofApp(id), sealed)
	if err != nil {
		return nil, fault.Wrap("open the secret of the authenticator app", err)
	}
	if step, right := match(key.Reveal(), code.Reveal(), last, now); right {
		_, err = tx.Exec(ctx, `UPDATE authenticator_apps SET last_step = $2, last_used_at = $3, failures = 0, blocked_until = NULL WHERE user_id = $1`, userID, step, now)
	} else {
		refusal = InvalidCode()
		_, err = tx.Exec(ctx, `UPDATE authenticator_apps SET failures = $2, blocked_until = $3 WHERE user_id = $1`, userID, failures+1, blockedAfter(failures+1, now))
	}
	return refusal, fault.Wrap("record the code of an authenticator app", err)
}

func blockedAfter(failures int, now time.Time) *time.Time {
	if failures < freeFailures {
		return nil
	}
	until := now.Add(min(firstWait<<min(failures-freeFailures, mostDoublings), longestWait))
	return &until
}

func match(key, code string, after int64, now time.Time) (step int64, right bool) {
	code = strings.NewReplacer(" ", "", "-", "").Replace(code)
	for _, shift := range []time.Duration{0, -period, period} {
		at := now.Add(shift)
		if step := at.Unix() / secondsInPeriod; step > after {
			if valid, err := totp.ValidateCustom(code, key, at, totp.ValidateOpts{Period: uint(secondsInPeriod), Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}); err == nil && valid {
				return step, true
			}
		}
	}
	return 0, false
}
