package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
)

const auditActivityKey = "audit/orders_activity.csv"

func (s *AuditService) archiveDeletedAudit() error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.GetContext(ctx, &locked, "SELECT pg_try_advisory_xact_lock($1::bigint)", auditExportLock); err != nil || !locked {
		return err
	}

	var events []auditEvent
	err = tx.SelectContext(ctx, &events, `
		SELECT id, order_id, order_number, action, occurred_at, snapshot
		FROM order_audit_events e
		WHERE action = 'deleted' AND exported_at IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = e.order_id)
		  AND NOT EXISTS (
		      SELECT 1 FROM order_audit_events pending
		      WHERE pending.order_id = e.order_id AND pending.exported_at IS NULL
		  )
		ORDER BY id DESC LIMIT 100
	`)
	if err != nil || len(events) == 0 {
		return err
	}
	client, err := newR2StorageClient(ctx, s.cfg)
	if err != nil {
		return err
	}
	snapshot, err := s.readAuditObject(ctx, client)
	if err != nil {
		return err
	}
	orderIDs := s.verifiedDeletedOrders(snapshot.records, events)
	if len(orderIDs) == 0 {
		return errors.New("no final order CSV rows could be verified")
	}
	activity, err := queryActivityRows(ctx, tx, " WHERE order_id = ANY($1::uuid[])", pq.Array(orderIDs))
	if err != nil {
		return err
	}
	var required bool
	if err := tx.GetContext(ctx, &required, "SELECT activity_archived FROM audit_storage_state WHERE id = 1"); err != nil {
		return err
	}
	archive, err := s.readAuditCSVObject(ctx, client, auditActivityKey, auditActivityHeader)
	switch {
	case isMissingAuditObject(err) && !required:
		archive.records = [][]string{auditActivityHeader}
	case err != nil:
		return fmt.Errorf("read order activity archive: %w", err)
	}
	records, err := mergeAuditActivity(auditRange{}, archive.records, activity)
	if err != nil {
		return err
	}
	data, err := encodeAuditCSV(records)
	if err != nil {
		return err
	}
	if err := s.writeAuditCSVObject(ctx, client, auditActivityKey, "orders_activity", archive, data); err != nil {
		return err
	}
	verified, err := s.readAuditCSVObject(ctx, client, auditActivityKey, auditActivityHeader)
	if err != nil {
		return err
	}
	if !bytes.Equal(verified.data, data) {
		return errors.New("order activity archive did not match the saved CSV")
	}
	if _, err := tx.ExecContext(ctx, "UPDATE audit_storage_state SET activity_archived = TRUE WHERE id = 1"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM order_audit_events WHERE order_id = ANY($1::uuid[])", pq.Array(orderIDs)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *AuditService) verifiedDeletedOrders(records [][]string, events []auditEvent) []string {
	byTitle := make(map[string][]string, len(records)-1)
	for _, row := range records[1:] {
		byTitle[row[0]] = row
	}
	orderIDs := make([]string, 0, len(events))
	for _, event := range events {
		expected, err := s.snapshotRow(event)
		if err != nil {
			log.Error().Err(err).Str("order_id", event.OrderID).Msg("audit: retained unverified deleted order")
			continue
		}
		// encoding/csv normalizes CRLF sequences when reading the stored data.
		for i := range expected {
			expected[i] = strings.ReplaceAll(expected[i], "\r\n", "\n")
		}
		if !slices.Equal(byTitle[expected[0]], expected) {
			log.Warn().Str("order_id", event.OrderID).Msg("audit: final CSV row did not match the deletion snapshot")
			continue
		}
		orderIDs = append(orderIDs, event.OrderID)
	}
	return orderIDs
}

func (s *AuditService) activityRows(ctx context.Context, db sqlx.QueryerContext, period auditRange) ([][]string, error) {
	var where string
	var args []any
	if !period.from.IsZero() {
		where = " WHERE occurred_at >= $1 AND occurred_at < $2"
		args = append(args, period.from, period.to)
	}
	live, err := queryActivityRows(ctx, db, where, args...)
	if err != nil {
		return nil, err
	}
	// Read PostgreSQL first. A row removed before that query is already in R2;
	// a concurrent archive can appear in both sources and is deduplicated.
	var archived bool
	if err := db.QueryRowxContext(ctx, "SELECT activity_archived FROM audit_storage_state WHERE id = 1").Scan(&archived); err != nil {
		log.Warn().Err(err).Msg("audit: order activity state unavailable")
		return nil, errors.New("order activity could not be loaded")
	}
	if !archived {
		return live, nil
	}
	if !s.enabled() {
		return nil, errors.New("archived order activity storage is not configured")
	}
	client, err := newR2StorageClient(ctx, s.cfg)
	if err == nil {
		var archive auditObject
		archive, err = s.readAuditCSVObject(ctx, client, auditActivityKey, auditActivityHeader)
		if err == nil {
			return mergeAuditActivity(period, archive.records, live)
		}
	}
	log.Warn().Err(err).Msg("audit: archived order activity unavailable")
	return nil, errors.New("archived order activity could not be read")
}

func mergeAuditActivity(period auditRange, groups ...[][]string) ([][]string, error) {
	type rowKey struct {
		orderID string
		eventID int64
	}
	type stampedRow struct {
		row      []string
		key      rowKey
		occurred time.Time
	}
	seen := make(map[rowKey][]string)
	var entries []stampedRow
	for _, group := range groups {
		for _, row := range group[1:] {
			id, idErr := strconv.ParseInt(row[0], 10, 64)
			occurred, timeErr := time.Parse(time.RFC3339Nano, row[5])
			if idErr != nil || timeErr != nil {
				return nil, errors.New("the order activity CSV contains an invalid event ID or timestamp")
			}
			if !period.from.IsZero() && (occurred.Before(period.from) || !occurred.Before(period.to)) {
				continue
			}
			key := rowKey{orderID: row[1], eventID: id}
			if existing := seen[key]; existing != nil {
				if !slices.Equal(existing, row) {
					return nil, errors.New("the order activity sources disagree on an event")
				}
				continue
			}
			seen[key] = row
			entries = append(entries, stampedRow{row: row, key: key, occurred: occurred})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if timeOrder := entries[i].occurred.Compare(entries[j].occurred); timeOrder != 0 {
			return timeOrder < 0
		}
		if entries[i].key.eventID != entries[j].key.eventID {
			return entries[i].key.eventID < entries[j].key.eventID
		}
		return entries[i].key.orderID < entries[j].key.orderID
	})
	records := make([][]string, 1, len(entries)+1)
	records[0] = auditActivityHeader
	for _, entry := range entries {
		records = append(records, entry.row)
	}
	return records, nil
}
