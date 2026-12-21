package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthReportsReadiness(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ready  bool
		status int
		body   string
	}{
		{"ready", true, http.StatusOK, `{"status":"ok"}`},
		{"unavailable", false, http.StatusServiceUnavailable, `{"status":"not_ready"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			healthHandler(func(ctx context.Context) bool {
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("readiness probe needs a deadline")
				}
				return tc.ready
			}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
			if rec.Code != tc.status || rec.Body.String() != tc.body {
				t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
			}
		})
	}
}
