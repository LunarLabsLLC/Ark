package kit

import (
	"context"
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const Duty = "I understand that whoever has this password can read every backup that this organization will ever make in repositories of this generation."

type Kit struct {
	ID            string     `json:"id"`
	Generation    int        `json:"generation"`
	State         string     `json:"state"`
	CustodianID   string     `json:"custodian_id"`
	Custodian     string     `json:"custodian"`
	DeliveredAt   time.Time  `json:"delivered_at"`
	AcceptedAt    *time.Time `json:"accepted_at"`
	AccountHolder *string    `json:"account_holder"`
	Duty          string     `json:"duty"`
}

type Delivery struct {
	Kit      Kit    `json:"kit"`
	Password string `json:"password"`
}

type Service struct {
	pool  *pgxpool.Pool
	vault *sealing.Vault
	gate  gate.Gate
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, gate gate.Gate) *Service {
	return &Service{pool: pool, vault: vault, gate: gate}
}

func sealedAt(id string) sealing.Place {
	return sealing.Place{Table: "recovery_kits", Column: "sealed_password", Row: id}
}

func Find(ctx context.Context, db database.Querier, orgID string) (Kit, error) {
	rows, err := db.Query(ctx, `
		SELECT k.id::text, k.generation, CASE WHEN k.accepted THEN 'accepted' ELSE 'delivered' END, k.custodian_id::text, u.name, k.delivered_at, k.accepted_at, k.account_holder, $2::text
		FROM recovery_kits k JOIN users u ON u.id = k.custodian_id WHERE k.organization_id = $1 AND k.voided_at IS NULL`, orgID, Duty)
	return database.One(rows, err, pgx.RowToStructByPos[Kit], "recovery kit")
}

func (s *Service) Find(ctx context.Context, grant authz.Grant) (Kit, error) {
	return Find(ctx, s.pool, grant.OrgID)
}

func (s *Service) change(ctx context.Context, grant authz.Grant, do func(pgx.Tx, authz.Grant) error) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.EncryptionManage, do)
}

func (s *Service) Deliver(ctx context.Context, grant authz.Grant) (delivery Delivery, err error) {
	if err := s.gate.Check(bucket.Kinds...); err != nil {
		return Delivery{}, err
	}
	err = s.change(ctx, grant, func(tx pgx.Tx, grant authz.Grant) error {
		id, password := uuid.NewString(), secret.New(token.New())
		_, err := tx.Exec(ctx, `INSERT INTO recovery_kits (id, organization_id, sealed_password, custodian_id) VALUES ($1, $2, $3, $4)`,
			id, grant.OrgID, s.vault.Seal(sealedAt(id), password), grant.UserID)
		if constraint, _ := database.UniqueViolation(err); constraint == "recovery_kits_one_delivery" {
			return problem.Conflict("already_delivered", "The recovery password of this organization was delivered already. Nobody can see it a second time.")
		}
		if err != nil {
			return fault.Wrap("store the recovery kit", err)
		}
		if delivery.Kit, err = Find(ctx, tx, grant.OrgID); err != nil {
			return err
		}
		delivery.Password = password.Reveal()
		return record(ctx, tx, grant, "recovery_kit.deliver", delivery.Kit)
	})
	if err != nil {
		return Delivery{}, err
	}
	return delivery, nil
}

type Acceptance struct {
	Password      secret.Secret `json:"password"`
	Duty          string        `json:"duty"`
	AccountHolder string        `json:"account_holder"`
}

func (s *Service) Accept(ctx context.Context, grant authz.Grant, in Acceptance) (accepted Kit, err error) {
	if err := s.gate.Check(bucket.Kinds...); err != nil {
		return Kit{}, err
	}
	var fields validate.Fields
	in.AccountHolder = fields.Name("account_holder", in.AccountHolder)
	if in.Duty != Duty {
		fields.Add("duty", "must be the sentence that came with the password, word for word")
	}
	if err := fields.Err(); err != nil {
		return Kit{}, err
	}
	err = s.change(ctx, grant, func(tx pgx.Tx, grant authz.Grant) error {
		found, err := Find(ctx, tx, grant.OrgID)
		switch {
		case err != nil:
			return err
		case found.CustodianID != grant.UserID:
			return problem.Forbidden("not_custodian", "Only the person who received the password can accept it, from their own account.")
		case found.AcceptedAt != nil:
			return problem.Conflict("already_accepted", "This recovery kit was accepted already.")
		}
		password, err := s.Password(ctx, tx, found.ID)
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(password.Reveal()), []byte(in.Password.Reveal())) != 1 {
			return problem.FailedProof("password", "is not the password that was delivered")
		}
		if _, err := tx.Exec(ctx, `UPDATE recovery_kits SET accepted_at = clock_timestamp(), account_holder = $2 WHERE id = $1`, found.ID, in.AccountHolder); err != nil {
			return fault.Wrap("accept the recovery kit", err)
		}
		if accepted, err = Find(ctx, tx, grant.OrgID); err != nil {
			return err
		}
		return record(ctx, tx, grant, "recovery_kit.accept", accepted)
	})
	return accepted, err
}

func (s *Service) Void(ctx context.Context, grant authz.Grant) error {
	return s.change(ctx, grant, func(tx pgx.Tx, grant authz.Grant) error {
		found, err := Find(ctx, tx, grant.OrgID)
		if err != nil {
			return err
		}
		if found.AcceptedAt != nil {
			return problem.Conflict("already_accepted", "An accepted recovery kit stays. The daily passwords still open the repositories when its password is lost.")
		}
		if _, err := tx.Exec(ctx, `UPDATE recovery_kits SET voided_at = clock_timestamp(), voided_by = $2 WHERE id = $1`, found.ID, grant.UserID); err != nil {
			return fault.Wrap("void the recovery kit", err)
		}
		return record(ctx, tx, grant, "recovery_kit.void", found)
	})
}

func (s *Service) Password(ctx context.Context, db database.Querier, id string) (secret.Secret, error) {
	var sealed []byte
	if err := db.QueryRow(ctx, `SELECT sealed_password FROM recovery_kits WHERE id = $1`, id).Scan(&sealed); err != nil {
		return secret.Secret{}, fault.Wrap("read the recovery password", err)
	}
	password, err := s.vault.Open(sealedAt(id), sealed)
	return password, fault.Wrap("open the recovery password", err)
}

func record(ctx context.Context, tx pgx.Tx, grant authz.Grant, action string, k Kit) error {
	return tenancy.Record(ctx, tx, grant, action, "recovery_kit", k.ID, k.Custodian, map[string]any{
		"generation": k.Generation, "custodian": k.CustodianID, "account_holder": k.AccountHolder,
	})
}
