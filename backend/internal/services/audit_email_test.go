package services

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestScheduledOrderReportUsesClosedISTPeriods(t *testing.T) {
	for _, tc := range []struct {
		kind, start, end, label string
	}{
		{"daily", "2026-12-31", "2027-01-01", "2026-12-31"},
		{"monthly", "2026-12-01", "2027-01-01", "2026-12"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			from, err := time.ParseInLocation(auditDateLayout, tc.start, ist)
			if err != nil {
				t.Fatal(err)
			}
			period, title := scheduledOrderReport(tc.kind, from)
			if period.label != tc.label || period.to.Format(auditDateLayout) != tc.end ||
				period.to.Location() != ist || !strings.Contains(title, "Orders by Creation Date") {
				t.Fatalf("unexpected scheduled report: %v, %s", period, title)
			}

			records := [][]string{csvHeader}
			for _, created := range []time.Time{period.from.Add(-time.Minute), period.from, period.to.Add(-time.Minute), period.to} {
				row := make([]string, len(csvHeader))
				row[10] = created.Format(auditTimestampLayout)
				records = append(records, row)
			}
			rows, err := filterOrderRows(records, period)
			if err != nil || len(rows) != 3 {
				t.Fatalf("expected the header and two orders created in the period, got %d rows: %v", len(rows), err)
			}
			if got := orderReportSummary(rows); got != "Orders in the exported snapshot: 2\n" {
				t.Fatalf("unexpected order summary: %q", got)
			}
		})
	}
}

func TestAuditEmailIncludesCSVAttachment(t *testing.T) {
	for _, tc := range []struct {
		filename string
		body     string
		records  [][]string
	}{
		{
			filename: "orders_today_2026-12-20.csv",
			body:     "Orders in the exported snapshot: 1",
			records: [][]string{
				{"order_id", "order_description", "order_value"},
				{"Order #1", "First line\n" + strings.Repeat("second line ", 12), "₹15.50"},
			},
		},
		{
			filename: "order_activity_2026-12.csv",
			records: [][]string{
				{"event_id", "order_uuid", "order_number", "actor_id", "action", "occurred_at_ist"},
				{"1", "order-uuid", "1", "actor-uuid", "created", "2026-12-20T09:00:00+05:30"},
				{"2", "order-uuid", "1", "actor-uuid", "restored", "2026-12-20T09:10:00+05:30"},
			},
		},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			body := tc.body
			if body == "" {
				body = activitySummary(tc.records)
				if !strings.Contains(body, "Total order actions: 2") || !strings.Contains(body, "Restored: 1") {
					t.Fatalf("summary does not match activity rows: %q", body)
				}
			}
			csvData, err := encodeAuditDownload(tc.records)
			if err != nil {
				t.Fatal(err)
			}
			var message bytes.Buffer
			err = writeAuditEmail(&message, "audit@example.com", []string{"admin@example.com"},
				"Gift Highway — Audit", body, tc.filename, csvData)
			if err != nil {
				t.Fatal(err)
			}
			email, err := mail.ReadMessage(&message)
			if err != nil {
				t.Fatal(err)
			}
			contentType, params, err := mime.ParseMediaType(email.Header.Get("Content-Type"))
			if err != nil || contentType != "multipart/mixed" {
				t.Fatalf("message content type = %q, error = %v", contentType, err)
			}
			parts := multipart.NewReader(email.Body, params["boundary"])
			summary, err := parts.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(summary)
			if err != nil || strings.ReplaceAll(string(data), "\r\n", "\n") != body {
				t.Fatalf("summary = %q, error = %v", data, err)
			}
			attachment, err := parts.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			if attachment.FileName() != tc.filename || attachment.Header.Get("Content-Type") != "text/csv; charset=utf-8" {
				t.Fatalf("unexpected headers: %v", attachment.Header)
			}
			encoded, err := io.ReadAll(attachment)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(encoded), "\r\n") {
				if len(line) > 76 {
					t.Fatalf("attachment line is %d characters", len(line))
				}
			}
			data, err = base64.StdEncoding.DecodeString(string(encoded))
			if err != nil || !bytes.Equal(data, csvData) {
				t.Fatalf("attachment CSV differs from the download: %q, error = %v", data, err)
			}
			if _, err := parts.NextPart(); err != io.EOF {
				t.Fatalf("expected end of message, got %v", err)
			}
		})
	}
}
