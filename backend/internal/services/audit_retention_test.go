package services

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/company/app/backend/internal/models"
)

func TestVerifyFinalOrderBeforePurgingAudit(t *testing.T) {
	s := &AuditService{}
	deletedAt := time.Date(2026, 12, 20, 10, 15, 0, 0, ist)
	order := models.OrderWithNames{
		ID: "first", Title: "Order #1", OrderNumber: 1, IsArchived: true,
		ArchivedAt: &deletedAt, Status: "cancelled", OrderDescription: "Line 1\r\nLine 2",
	}
	makeEvent := func(order models.OrderWithNames) auditEvent {
		t.Helper()
		snapshot, err := json.Marshal(order)
		if err != nil {
			t.Fatal(err)
		}
		return auditEvent{OrderID: order.ID, OrderNumber: order.OrderNumber, Action: "deleted", OccurredAt: deletedAt, Snapshot: snapshot}
	}
	first := makeEvent(order)
	order.ID, order.Title, order.OrderNumber = "second", "Order #2", 2
	second := makeEvent(order)
	rows, err := s.applyAuditEvents([][]string{csvHeader}, []auditEvent{first, second})
	if err != nil {
		t.Fatal(err)
	}
	rows[2][auditDeletedColumn] = "—"
	data, err := encodeAuditCSV(rows)
	if err != nil {
		t.Fatal(err)
	}
	rows, err = readAuditRecords(data)
	if err != nil {
		t.Fatal(err)
	}
	got := s.verifiedDeletedOrders(rows, []auditEvent{first, second})
	if !slices.Equal(got, []string{first.OrderID}) {
		t.Fatalf("only the verified final row can be purged, got %v", got)
	}
}

func TestMergeAuditActivityKeepsArchivedEventsAndDeduplicatesRetries(t *testing.T) {
	period, err := parseAuditRange(time.Now(), "custom", "2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	outside := []string{"1", "one", "1", "admin", "created", "2026-12-19T23:59:59+05:30"}
	archived := []string{"2", "one", "1", "admin", "deleted", "2026-12-20T00:00:00+05:30"}
	live := []string{"3", "two", "2", "admin", "created", "2026-12-20T00:00:01+05:30"}
	rows, err := mergeAuditActivity(period, [][]string{auditActivityHeader, outside, archived}, [][]string{auditActivityHeader, live, archived})
	if err != nil || len(rows) != 3 || !slices.Equal(rows[1], archived) || !slices.Equal(rows[2], live) {
		t.Fatalf("merged activity: %v, %v", rows, err)
	}
	conflict := slices.Clone(archived)
	conflict[activityActionColumn] = "restored"
	if _, err := mergeAuditActivity(period, rows, [][]string{auditActivityHeader, conflict}); err == nil {
		t.Fatal("conflicting records cannot be archived")
	}
}
