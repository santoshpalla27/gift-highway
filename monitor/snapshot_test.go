package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotSharesConcurrentReads(t *testing.T) {
	var calls atomic.Int32
	unblock := make(chan struct{})
	s := snapshot[int]{interval: time.Minute, collect: func() (int, error) {
		calls.Add(1)
		<-unblock
		return 7, nil
	}}
	var requests sync.WaitGroup
	for range 8 {
		requests.Go(func() {
			value, sampledAt, state, err := s.read(context.Background(), false)
			if value != 7 || sampledAt.IsZero() || state != "current" || err != nil {
				t.Errorf("unexpected snapshot: %v %v %q %v", value, sampledAt, state, err)
			}
		})
	}
	close(unblock)
	requests.Wait()
	if calls.Load() != 1 {
		t.Fatalf("collector ran %d times", calls.Load())
	}
}

func TestSnapshotKeepsLastGoodValueOnFailure(t *testing.T) {
	s := snapshot[int]{interval: time.Minute, collect: func() (int, error) { return 7, nil }}
	_, firstSample, _, err := s.read(context.Background(), false)
	if err != nil || firstSample.IsZero() {
		t.Fatalf("expected first sample, got %v %v", firstSample, err)
	}
	s.mu.Lock()
	s.attemptedAt = firstSample.Add(-time.Minute)
	s.collect = func() (int, error) { return 0, errors.New("docker unavailable") }
	s.mu.Unlock()
	value, sampledAt, state, err := s.read(context.Background(), false)
	if value != 7 || !sampledAt.Equal(firstSample) || state != "stale" || err != nil {
		t.Fatalf("expected stale data from previous collection, got %v %v %q %v", value, sampledAt, state, err)
	}
}
