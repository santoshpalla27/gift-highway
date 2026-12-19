package services

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"testing"

	"github.com/company/app/backend/internal/models"
)

func TestAuditBatchUpdatesOnlyMatchingOrders(t *testing.T) {
	service := &AuditService{}
	first := models.OrderWithNames{OrderNumber: 1, Title: "Order #1", IsArchived: true}
	second := models.OrderWithNames{OrderNumber: 2, Title: "Order #2", IsArchived: true}
	other := models.OrderWithNames{OrderNumber: 3, Title: "Order #3", IsArchived: true}
	var initial bytes.Buffer
	if err := csv.NewWriter(&initial).WriteAll([][]string{
		csvHeader, service.orderToRow(&first), service.orderToRow(&second), service.orderToRow(&other),
	}); err != nil {
		t.Fatal(err)
	}
	first.IsArchived, second.IsArchived = false, false
	restored := service.syncRows(initial.Bytes(), []*models.OrderWithNames{&first, &second})
	rows, err := csv.NewReader(bytes.NewReader(restored)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{csvHeader, service.orderToRow(&first), service.orderToRow(&second), service.orderToRow(&other)}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("unexpected restored CSV rows: %v", rows)
	}
	deleted := service.markDeletedRows(restored, []int{1, 2}, "deleted at")
	rows, err = csv.NewReader(bytes.NewReader(deleted)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want[1][12] = "deleted at"
	want[2][12] = "deleted at"
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("unexpected deleted CSV rows: %v", rows)
	}
}
