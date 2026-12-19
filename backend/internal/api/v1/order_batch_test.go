package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/company/app/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	batchFirst  = "9c220fe8-955f-4222-8b3a-93198d8b9580"
	batchSecond = "166342eb-0df9-495b-ba69-b581035f5658"
	batchThird  = "dd15a136-34d1-4ff5-bae2-cf889a1d7a4b"
)

func TestOrderBatchReturnsResultsOncePerOrder(t *testing.T) {
	var calls []string
	response := requestOrderBatch(t, "admin", []string{batchFirst, strings.ToUpper(batchFirst), batchSecond, batchThird},
		func(_ context.Context, id string) error {
			calls = append(calls, id)
			switch id {
			case batchSecond:
				return sql.ErrNoRows
			case batchThird:
				return errors.New("database unavailable")
			default:
				return nil
			}
		})
	if response.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", response.Code, response.Body.String())
	}

	var body struct {
		Results   []orderBatchResult
		Reference string
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := []orderBatchResult{
		{ID: batchFirst, Status: "succeeded"},
		{ID: batchSecond, Status: "skipped", Reason: "state_changed"},
		{ID: batchThird, Status: "failed", Reason: "server_error"},
	}
	if !reflect.DeepEqual(body.Results, want) {
		t.Fatalf("got %+v, want %+v", body.Results, want)
	}
	if _, err := uuid.Parse(body.Reference); err != nil {
		t.Fatalf("invalid log reference %q: %v", body.Reference, err)
	}
	if !reflect.DeepEqual(calls, []string{batchFirst, batchSecond, batchThird}) {
		t.Fatalf("unexpected mutation calls: %v", calls)
	}
}

func TestOrderBatchFailureReasons(t *testing.T) {
	for _, tc := range []struct {
		err     error
		started bool
		want    string
	}{
		{context.DeadlineExceeded, false, "batch_timeout"},
		{context.DeadlineExceeded, true, "order_timeout"},
		{context.Canceled, true, "request_interrupted"},
		{&pq.Error{Code: "55P03"}, true, "database_busy"},
		{&pq.Error{Code: "57014"}, true, "query_canceled"},
		{errors.New("internal connection detail"), true, "server_error"},
	} {
		if got := orderBatchFailureReason(tc.err, tc.started); got != tc.want {
			t.Errorf("got %q, want %q for %v (started=%t)", got, tc.want, tc.err, tc.started)
		}
	}
}

func TestOrderBatchStreamsBeforeTheNextOrderCompletes(t *testing.T) {
	next := make(chan struct{})
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		runOrderBatch(c, func(ctx context.Context, id string) error {
			if id == batchFirst {
				return nil
			}
			select {
			case <-next:
				return sql.ErrNoRows
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	})
	server := httptest.NewServer(router)
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(
		`{"ids":["`+batchFirst+`","`+batchSecond+`"]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/x-ndjson, application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("unexpected stream response: %s, %s", response.Status, response.Header.Get("Content-Type"))
	}
	decoder := json.NewDecoder(response.Body)
	var event struct {
		Result    orderBatchResult
		Reference string
	}
	if err := decoder.Decode(&event); err != nil || event.Result.ID != batchFirst || event.Result.Status != "succeeded" {
		t.Fatalf("first result did not arrive before releasing the second order: %+v, %v", event, err)
	}
	reference := event.Reference
	close(next)
	if err := decoder.Decode(&event); err != nil || event.Result.ID != batchSecond || event.Result.Status != "skipped" || event.Reference != reference {
		t.Fatalf("unexpected second result: %+v, %v", event, err)
	}
}

func TestOrderBatchRejectsBeforeChangingAnyOrder(t *testing.T) {
	oversized := make([]string, maxOrderBatchSize+1)
	for index := range oversized {
		oversized[index] = batchFirst
	}
	for _, tc := range []struct {
		name string
		role string
		ids  []string
		code int
	}{
		{name: "staff", role: "staff", ids: []string{batchFirst}, code: http.StatusForbidden},
		{name: "empty", role: "admin", code: http.StatusBadRequest},
		{name: "oversized", role: "admin", ids: oversized, code: http.StatusBadRequest},
		{name: "invalid ID after valid ID", role: "admin", ids: []string{batchFirst, "bad"}, code: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := requestOrderBatch(t, tc.role, tc.ids, func(context.Context, string) error {
				t.Fatal("invalid request reached mutation")
				return nil
			})
			if response.Code != tc.code {
				t.Fatalf("got HTTP %d, want %d: %s", response.Code, tc.code, response.Body.String())
			}
		})
	}
}

func requestOrderBatch(t *testing.T, role string, ids []string, apply func(context.Context, string) error) *httptest.ResponseRecorder {
	t.Helper()
	router := gin.New()
	router.POST("/orders/:id/archive", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	router.POST("/orders/bulk/archive", func(c *gin.Context) {
		c.Set("user_role", role)
	}, middleware.RequireRole("admin"), func(c *gin.Context) {
		runOrderBatch(c, apply)
	})

	body, err := json.Marshal(map[string][]string{"ids": ids})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/orders/bulk/archive", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
