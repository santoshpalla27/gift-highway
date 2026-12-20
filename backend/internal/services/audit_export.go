package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/company/app/backend/internal/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
)

type auditEvent struct {
	ID          int64     `db:"id"`
	OrderNumber int       `db:"order_number"`
	Action      string    `db:"action"`
	OccurredAt  time.Time `db:"occurred_at"`
	Snapshot    []byte    `db:"snapshot"`
}

func (s *AuditService) StartCron() {
	if s.enabled() {
		go runAuditWorker("export", 10*time.Second, s.exportPendingEvents)
	}
	if s.emailEnabled() {
		go runAuditWorker("daily report", time.Minute, func() error { return s.sendScheduledReport("daily") })
		go runAuditWorker("monthly report", time.Minute, func() error { return s.sendScheduledReport("monthly") })
	}
}

func runAuditWorker(name string, interval time.Duration, work func() error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := work(); err != nil {
			log.Error().Err(err).Str("worker", name).Msg("audit: background work will be retried")
		}
		<-ticker.C
	}
}

func (s *AuditService) exportPendingEvents() error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize projection across servers. The storage ETag also protects against
	// CSV changes made outside this worker.
	const auditExportLock = 1934684517
	var locked bool
	if err := tx.GetContext(ctx, &locked, "SELECT pg_try_advisory_xact_lock($1::bigint)", auditExportLock); err != nil || !locked {
		return err
	}
	var events []auditEvent
	err = tx.SelectContext(ctx, &events, `
		SELECT id, order_number, action, occurred_at, snapshot
		FROM order_audit_events WHERE exported_at IS NULL ORDER BY id LIMIT 500
	`)
	if err != nil || len(events) == 0 {
		return err
	}
	var previouslyExported bool
	if err := tx.GetContext(ctx, &previouslyExported, "SELECT EXISTS (SELECT 1 FROM order_audit_events WHERE exported_at IS NOT NULL)"); err != nil {
		return err
	}
	client, err := s.newR2Client(ctx)
	if err != nil {
		return err
	}
	if err := s.exportSnapshot(ctx, client, events, previouslyExported); err != nil {
		return err
	}
	ids := make([]int64, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE order_audit_events SET exported_at = clock_timestamp() WHERE id = ANY($1)", pq.Array(ids)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *AuditService) applyAuditEvents(records [][]string, events []auditEvent) ([][]string, error) {
	const deletedColumn = 12
	positions := make(map[string]int, len(records)-1)
	for i := 1; i < len(records); i++ {
		positions[records[i][0]] = i
	}
	for _, event := range events {
		var order models.OrderWithNames
		if err := json.Unmarshal(event.Snapshot, &order); err != nil {
			return nil, fmt.Errorf("decode order audit event %d: %w", event.ID, err)
		}
		if order.OrderNumber != event.OrderNumber || order.Title == "" {
			return nil, fmt.Errorf("invalid order snapshot for audit event %d", event.ID)
		}
		index, exists := positions[order.Title]
		if exists && records[index][deletedColumn] != "" && records[index][deletedColumn] != "—" {
			// An uploaded deletion is terminal, including when a worker replays
			// a batch whose upload succeeded before its DB commit failed.
			continue
		}
		row := s.orderToRow(&order)
		if event.Action == "deleted" {
			row[deletedColumn] = event.OccurredAt.In(ist).Format(auditTimestampLayout)
		}
		if exists {
			records[index] = row
		} else {
			positions[order.Title] = len(records)
			records = append(records, row)
		}
	}
	return records, nil
}

func (s *AuditService) activityRows(ctx context.Context, period auditRange) ([][]string, error) {
	query := `SELECT id, order_id, order_number, actor_id, action, occurred_at FROM order_audit_events`
	var args []any
	if !period.from.IsZero() {
		query += " WHERE occurred_at >= $1 AND occurred_at < $2"
		args = append(args, period.from, period.to)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY occurred_at, id", args...)
	if err != nil {
		log.Warn().Err(err).Msg("audit: activity export unavailable")
		return nil, errors.New("order activity could not be loaded")
	}
	defer rows.Close()
	records := [][]string{{"event_id", "order_uuid", "order_number", "actor_id", "action", "occurred_at_ist"}}
	for rows.Next() {
		var eventID int64
		var number int
		var orderID, actorID, action string
		var occurred time.Time
		if err := rows.Scan(&eventID, &orderID, &number, &actorID, &action, &occurred); err != nil {
			log.Warn().Err(err).Msg("audit: could not read activity row")
			return nil, errors.New("order activity could not be read")
		}
		records = append(records, []string{strconv.FormatInt(eventID, 10), orderID, strconv.Itoa(number),
			actorID, action, occurred.In(ist).Format(time.RFC3339Nano)})
	}
	if err := rows.Err(); err != nil {
		log.Warn().Err(err).Msg("audit: incomplete activity export")
		return nil, errors.New("order activity could not be read completely")
	}
	return records, nil
}

func activitySummary(ctx context.Context, db sqlx.QueryerContext, period auditRange) (string, error) {
	query := "SELECT action, count(*) FROM order_audit_events"
	var args []any
	if !period.from.IsZero() {
		query += " WHERE occurred_at >= $1 AND occurred_at < $2"
		args = append(args, period.from, period.to)
	}
	rows, err := db.QueryContext(ctx, query+" GROUP BY action", args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	counts := make(map[string]int)
	var total int
	for rows.Next() {
		var action string
		var count int
		if err := rows.Scan(&action, &count); err != nil {
			return "", err
		}
		counts[action] = count
		total += count
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	var summary strings.Builder
	fmt.Fprintf(&summary, "Total order actions: %d\n", total)
	for _, category := range []struct{ key, label string }{
		{"created", "Created"}, {"updated", "Edited"}, {"status_changed", "Status changes"},
		{"archived", "Moved to Trash"}, {"restored", "Restored"}, {"deleted", "Permanently deleted"},
	} {
		fmt.Fprintf(&summary, "%s: %d\n", category.label, counts[category.key])
	}
	return summary.String(), nil
}
