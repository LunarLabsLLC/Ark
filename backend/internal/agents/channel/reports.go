package channel

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

var reasonFormat = regexp.MustCompile(`^[a-z_]{1,64}$`)

func check(batch *agentapi.Batch) error {
	var fields validate.Fields
	beat := &batch.Heartbeat
	for name, value := range map[string]*string{"heartbeat.version": &beat.Version, "heartbeat.platform": &beat.Platform} {
		text(&fields, name, value, 100)
	}
	choice(&fields, "heartbeat.isolation", beat.Isolation, agentapi.Isolations)
	choice(&fields, "heartbeat.problem", beat.Problem, agentapi.Problems)
	choice(&fields, "heartbeat.policy.problem", beat.Policy.Problem, agentapi.PolicyProblems)
	if beat.WaitingReports < 0 || beat.LostReports < 0 {
		fields.Add("heartbeat", "has a count below zero")
	}
	names(&fields, "heartbeat.policy.allowed_orders", beat.Policy.AllowedOrders)
	if len(batch.Reports) > agentapi.MostReports {
		fields.Add("reports", "must have at most "+strconv.Itoa(agentapi.MostReports)+" entries")
	}
	before := int64(0)
	for i := range batch.Reports {
		report := &batch.Reports[i]
		name := "reports." + strconv.Itoa(i)
		choice(&fields, name+".kind", report.Kind, agentapi.ReportKinds)
		if report.Number <= before {
			fields.Add(name+".number", "must be higher than the one before")
		}
		before = report.Number
		aboutOrder, withReason := report.Kind != agentapi.Started, report.Kind == agentapi.Refused || report.Kind == agentapi.Failed
		if aboutOrder != (report.Order > 0) {
			fields.Add(name+".order", "must be the number of an order, and only in a report about one")
		}
		if withReason != reasonFormat.MatchString(report.Reason) || !withReason && report.Reason != "" {
			fields.Add(name+".reason", "must be lowercase words, and only in a report that has one")
		}
		if report.Inventory != nil {
			checkInventory(&fields, name+".inventory", report.Inventory)
		}
	}
	return fields.Err()
}

func checkInventory(fields *validate.Fields, name string, found *agentapi.Inventory) {
	if len(found.FileSystems) > agentapi.MostSystems {
		fields.Add(name+".file_systems", "must have at most "+strconv.Itoa(agentapi.MostSystems)+" entries")
	}
	for i := range found.FileSystems {
		text(fields, name+".file_systems.path", &found.FileSystems[i].Path, agentapi.LongestPath)
		text(fields, name+".file_systems.type", &found.FileSystems[i].Type, agentapi.LongestType)
	}
	names(fields, name+".databases", found.Databases)
	names(fields, name+".container_runtimes", found.ContainerRuntimes)
}

func text(fields *validate.Fields, name string, value *string, most int) {
	if *value = validate.Printed(*value); *value == "" || utf8.RuneCountInString(*value) > most {
		fields.Add(name, "must have 1 to "+strconv.Itoa(most)+" characters")
	}
}

func names(fields *validate.Fields, name string, values []string) {
	const most = 50
	if len(values) > most {
		fields.Add(name, "must have at most "+strconv.Itoa(most)+" entries")
	}
	for i := range values {
		text(fields, name, &values[i], 100)
	}
}

func choice(fields *validate.Fields, name, value string, known []string) {
	if !slices.Contains(known, value) {
		fields.Add(name, "is not a value that Ark knows")
	}
}

func (s *Service) Report(ctx context.Context, m authz.Machine, batch agentapi.Batch) (done agentapi.Received, err error) {
	if err := check(&batch); err != nil {
		return done, err
	}
	var refused error
	var received []agentapi.Report
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		received, refused = nil, nil
		h, err := lock(ctx, tx, m.ID, m.Key)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE agents SET heartbeat = $2 WHERE id = $1`, m.ID, batch.Heartbeat); err != nil {
			return fault.Wrap("store the heartbeat", err)
		}
		if !h.Confirmed {
			refused = notConfirmed()
			return nil
		}
		done.LastReport = h.lastReport
		for _, report := range batch.Reports {
			if report.Number <= h.lastReport {
				continue
			}
			if report.Number > max(done.LastReport+1, agentapi.HighestNumber) {
				return problem.InvalidField("reports.number", "is higher than any number that a machine reaches")
			}
			if err := apply(ctx, tx, h.Machine, report); err != nil {
				return err
			}
			received, done.LastReport = append(received, report), report.Number
		}
		_, err = tx.Exec(ctx, `UPDATE agents SET last_report = $2 WHERE id = $1`, m.ID, done.LastReport)
		return fault.Wrap("count the reports", err)
	})
	if err = errors.Join(err, refused); err != nil {
		return agentapi.Received{}, err
	}
	for _, report := range received {
		s.log.InfoContext(ctx, "report", "agent", m.ID, "number", report.Number, "kind", report.Kind, "order", report.Order, "at", report.At)
	}
	return done, nil
}

func apply(ctx context.Context, tx pgx.Tx, m authz.Machine, report agentapi.Report) error {
	if report.Kind == agentapi.Started {
		return nil
	}
	outcome := map[string]string{agentapi.Done: "done", agentapi.Refused: "refused", agentapi.Failed: "failed"}[report.Kind]
	var kind string
	err := tx.QueryRow(ctx, `
		UPDATE agent_orders SET outcome = $3, reason = nullif($4, ''), ended_at = least($5, clock_timestamp()), confirmed_at = coalesce(confirmed_at, clock_timestamp())
		WHERE agent_id = $1 AND number = $2 AND outcome IS NULL RETURNING kind`, m.ID, report.Order, outcome, report.Reason, report.At).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fault.Wrap("end the order", err)
	}
	if report.Inventory != nil && report.Kind == agentapi.Done {
		if _, err := tx.Exec(ctx, `UPDATE agents SET inventory = $2, inventory_at = least($3, clock_timestamp()) WHERE id = $1`, m.ID, report.Inventory, report.At); err != nil {
			return fault.Wrap("store the inventory", err)
		}
	}
	told := entry(m, results[kind], map[string]any{"order": report.Order})
	switch report.Kind {
	case agentapi.Refused:
		told.Refused = report.Reason
	case agentapi.Failed:
		told.Outcome, told.Details["cause"] = audit.Failed, report.Reason
	}
	return audit.Record(ctx, tx, told)
}
