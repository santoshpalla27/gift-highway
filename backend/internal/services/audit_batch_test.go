package services

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/company/app/backend/internal/models"
)

func TestAuditBatchProjectsAndReplaysOrderChanges(t *testing.T) {
	service := &AuditService{}
	first := models.OrderWithNames{OrderNumber: 1, Title: "Order #1", IsArchived: true}
	second := models.OrderWithNames{OrderNumber: 2, Title: "Order #2", IsArchived: true}
	other := models.OrderWithNames{OrderNumber: 3, Title: "Order #3", IsArchived: true}
	unlogged := models.OrderWithNames{OrderNumber: 4, Title: "Order #4", IsArchived: true}
	var initial bytes.Buffer
	if err := csv.NewWriter(&initial).WriteAll([][]string{
		csvHeader, service.orderToRow(&first), service.orderToRow(&second), service.orderToRow(&other),
	}); err != nil {
		t.Fatal(err)
	}
	first.IsArchived, second.IsArchived = false, false
	rows, err := readAuditRecords(initial.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 7, 4, 9, 30, 0, 0, ist)
	event := func(order models.OrderWithNames, action string) auditEvent {
		t.Helper()
		data, err := json.Marshal(order)
		if err != nil {
			t.Fatal(err)
		}
		return auditEvent{OrderNumber: order.OrderNumber, Action: action, OccurredAt: when, Snapshot: data}
	}
	secondArchived := second
	secondArchived.IsArchived = true
	events := []auditEvent{
		event(first, "restored"), event(secondArchived, "archived"),
		event(secondArchived, "deleted"), event(unlogged, "deleted"),
	}
	want := [][]string{csvHeader, service.orderToRow(&first), service.orderToRow(&secondArchived),
		service.orderToRow(&other), service.orderToRow(&unlogged)}
	want[2][12] = "04/07/2026 9:30 AM"
	want[4][12] = want[2][12]
	for i := 0; i < 2; i++ {
		rows, err = service.applyAuditEvents(rows, events)
		if err != nil || !reflect.DeepEqual(rows, want) {
			t.Fatalf("CSV projection attempt %d: %v, %v", i+1, rows, err)
		}
	}
}
