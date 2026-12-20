package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/company/app/backend/internal/config"
	"github.com/company/app/backend/internal/models"
)

func TestAuditSnapshotWriteConditions(t *testing.T) {
	service := &AuditService{cfg: &config.Config{AuditR2Bucket: "audit-test"}}
	order := models.OrderWithNames{OrderNumber: 1, Title: "Order #1"}
	snapshot, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	existing, err := encodeAuditCSV([][]string{csvHeader})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		status          int
		body            string
		recoverRequired bool
		wantWrites      []string
		wantErr         bool
	}{
		{"unavailable", 503, "", false, nil, true},
		{"wrong schema", 200, "customer_name\nExisting\n", false, nil, true},
		{"malformed tail", 200, string(existing) + "truncated,row\n", false, nil, true},
		{"missing bucket", 404, "<Error><Code>NoSuchBucket</Code></Error>", false, nil, true},
		{"missing key", 404, "<Error><Code>NoSuchKey</Code></Error>", false, []string{"create"}, false},
		{"missing previous export", 404, "<Error><Code>NoSuchKey</Code></Error>", true, nil, true},
		{"existing key", 200, string(existing), true, []string{"backup", "replace"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var writes []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.Header().Set("ETag", `"old"`)
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
					return
				}
				mu.Lock()
				defer mu.Unlock()
				switch {
				case r.URL.Path != "/audit-test/"+auditCSVKey && r.Header.Get("If-None-Match") == "*":
					writes = append(writes, "backup")
					data, _ := io.ReadAll(r.Body)
					if string(data) != string(existing) {
						t.Errorf("backup does not match previous CSV")
					}
				case r.Header.Get("If-None-Match") == "*":
					writes = append(writes, "create")
				case r.Header.Get("If-Match") == `"old"`:
					writes = append(writes, "replace")
				default:
					t.Errorf("unexpected unguarded write to %s", r.URL.Path)
				}
			}))
			defer server.Close()
			client := s3.New(s3.Options{
				BaseEndpoint: aws.String(server.URL), Region: "auto", UsePathStyle: true,
				Credentials: aws.AnonymousCredentials{}, Retryer: aws.NopRetryer{},
			})
			err := service.exportSnapshot(context.Background(), client, []auditEvent{
				{OrderNumber: order.OrderNumber, Action: "created", Snapshot: snapshot},
			}, tc.recoverRequired)
			mu.Lock()
			defer mu.Unlock()
			if (err != nil) != tc.wantErr || !reflect.DeepEqual(writes, tc.wantWrites) {
				t.Fatalf("writes = %v, error = %v", writes, err)
			}
		})
	}
}

func TestAuditDateRangesAndMultilineRecords(t *testing.T) {
	now := time.Date(2026, 7, 4, 8, 0, 0, 0, ist)
	for _, name := range []string{"unknown", "custom"} {
		if _, err := parseAuditRange(now, name, "2026-07-04", "2026-07-03"); !errors.Is(err, ErrInvalidAuditFilter) {
			t.Fatalf("range %q error = %v", name, err)
		}
	}
	period, err := parseAuditRange(now, "custom", "2026-07-04", "2026-07-04")
	if err != nil {
		t.Fatal(err)
	}
	service := &AuditService{}
	records := [][]string{csvHeader}
	for i, created := range []time.Time{period.from.Add(-time.Minute), period.from, period.to} {
		records = append(records, service.orderToRow(&models.OrderWithNames{
			Title: fmt.Sprintf("Order #%d", i), OrderDescription: "first line\nsecond line", CreatedAt: created,
		}))
	}
	data, err := encodeAuditCSV(records)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := readAuditRecords(data)
	if err != nil || len(parsed) != 4 {
		t.Fatalf("CSV count includes header and 3 orders: %d, %v", len(parsed), err)
	}
	filtered, err := filterOrderRows(parsed, period)
	if err != nil || len(filtered) != 2 || filtered[1][0] != "Order #1" {
		t.Fatalf("filtered CSV: %v, %v", filtered, err)
	}
	parsed[1][10] = "invalid"
	if rows, err := filterOrderRows(parsed, period); err == nil || rows != nil {
		t.Fatalf("invalid CSV creation date did not fail closed")
	}
}
