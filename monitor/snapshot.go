package main

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A snapshot is shared by all dashboard sessions. Concurrent refreshes wait
// for the same collection, and a failed collection keeps the last good sample.
type snapshot[T any] struct {
	mu          sync.Mutex
	interval    time.Duration
	collect     func() (T, error)
	data        T
	sampledAt   time.Time
	attemptedAt time.Time
	err         error
	inFlight    chan struct{}
}

func (s *snapshot[T]) read(ctx context.Context, refresh bool) (T, time.Time, string, error) {
	s.mu.Lock()
	interval := s.interval
	if refresh {
		// A manual refresh bypasses the normal interval, while rapid clicks
		// and simultaneous requests still share a sample.
		interval = min(interval, 5*time.Second)
	}
	if s.inFlight == nil && time.Since(s.attemptedAt) >= interval {
		s.inFlight = make(chan struct{})
		go s.sample(s.inFlight)
	}
	if done := s.inFlight; done != nil {
		s.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			var zero T
			return zero, time.Time{}, "", ctx.Err()
		}
		s.mu.Lock()
	}
	defer s.mu.Unlock()

	if s.sampledAt.IsZero() {
		return s.data, s.sampledAt, "", s.err
	}
	if s.err != nil {
		return s.data, s.sampledAt, "stale", nil
	}
	return s.data, s.sampledAt, "current", nil
}

func (s *snapshot[T]) sample(done chan struct{}) {
	value, err := s.collect()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attemptedAt = time.Now()
	if err == nil {
		s.data = value
		s.sampledAt = s.attemptedAt
	}
	s.err = err
	s.inFlight = nil
	close(done)
}

func snapshotResponse[T any](w http.ResponseWriter, r *http.Request, s *snapshot[T]) (T, bool) {
	value, at, state, err := s.read(r.Context(), r.URL.Query().Get("refresh") == "1")
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, err)
		return value, false
	}
	w.Header().Set("X-Monitor-State", state)
	w.Header().Set("X-Monitor-Sampled-At", strconv.FormatInt(at.Unix(), 10))
	return value, true
}
