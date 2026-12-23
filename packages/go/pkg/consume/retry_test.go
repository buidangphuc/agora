package consume

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu     sync.Mutex
	t      time.Time
	delays []time.Duration
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Unix(1_700_000_000, 0)} }

func (f *fakeClock) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) sleep(_ context.Context, d time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
	f.delays = append(f.delays, d)
	return true
}

func (f *fakeClock) clock() clock { return clock{now: f.now, sleep: f.sleep} }

func (f *fakeClock) maxDelay() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	var m time.Duration
	for _, d := range f.delays {
		m = max(m, d)
	}
	return m
}

func runRecordConsumer(t *testing.T, o Options, h Handler, fc *fakeClock, dlq *recordingDLQ) {
	t.Helper()
	client := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
	c, err := newConsumer(client, "g", h, dlq, o)
	if err != nil {
		t.Fatal(err)
	}
	c.clock = fc.clock()
	if err := runUntil(t, c.Run, func() { client.waitForEvent(t, "commit", 1) }); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestDefaultBudgetOutlastsTransientFailure(t *testing.T) {
	fc := newFakeClock()
	start := fc.now()
	dlq := &recordingDLQ{}
	calls := 0
	runRecordConsumer(t, Options{DLQTopic: "d"}, func(context.Context, Record) error {
		calls++
		if fc.now().Sub(start) < 2*time.Minute {
			return errors.New("db down")
		}
		return nil
	}, fc, dlq)
	if n := len(dlq.records()); n != 0 {
		t.Fatalf("dead-lettered %d records, want 0", n)
	}
	if calls <= 5 {
		t.Fatalf("handler calls = %d, want more than the old 5 attempts", calls)
	}
	if fc.maxDelay() > 30*time.Second {
		t.Fatalf("max delay = %v, want at most 30s", fc.maxDelay())
	}
}

func TestBudgetExhaustionDeadLetters(t *testing.T) {
	fc := newFakeClock()
	start := fc.now()
	dlq := &recordingDLQ{}
	runRecordConsumer(t, Options{DLQTopic: "d"}, func(context.Context, Record) error {
		return errors.New("db down")
	}, fc, dlq)
	if n := len(dlq.records()); n != 1 {
		t.Fatalf("dead-lettered %d records, want 1", n)
	}
	if spent := fc.now().Sub(start); spent > DefaultRetryBudget || spent < DefaultRetryBudget-30*time.Second {
		t.Fatalf("retried for %v, want just under %v", spent, DefaultRetryBudget)
	}
}

func TestExplicitMaxAttemptsIgnoresDefaultBudget(t *testing.T) {
	fc := newFakeClock()
	dlq := &recordingDLQ{}
	calls := 0
	runRecordConsumer(t, Options{DLQTopic: "d", MaxAttempts: 3}, func(context.Context, Record) error {
		calls++
		return errors.New("db down")
	}, fc, dlq)
	if calls != 3 {
		t.Fatalf("handler calls = %d, want 3", calls)
	}
	if n := len(dlq.records()); n != 1 {
		t.Fatalf("dead-lettered %d records, want 1", n)
	}
}

func TestBudgetWinsOverLargeAttemptLimit(t *testing.T) {
	fc := newFakeClock()
	dlq := &recordingDLQ{}
	calls := 0
	runRecordConsumer(t, Options{DLQTopic: "d", MaxAttempts: 1000, RetryBudget: time.Second}, func(context.Context, Record) error {
		calls++
		return errors.New("db down")
	}, fc, dlq)
	if calls >= 1000 || calls < 2 {
		t.Fatalf("handler calls = %d, want fewer than 1000 and a retry or more", calls)
	}
	if n := len(dlq.records()); n != 1 {
		t.Fatalf("dead-lettered %d records, want 1", n)
	}
}

func TestBatchDefaultBudgetOutlastsTransientFailure(t *testing.T) {
	fc := newFakeClock()
	start := fc.now()
	dlq := &recordingDLQ{}
	client := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 2}))
	c, err := newBatchConsumer(client, "g", func(context.Context, []Record) error {
		if fc.now().Sub(start) < 2*time.Minute {
			return errors.New("db down")
		}
		return nil
	}, dlq, BatchOptions{DLQTopic: "d"})
	if err != nil {
		t.Fatal(err)
	}
	c.clock = fc.clock()
	if err := runUntil(t, c.Run, func() { client.waitForEvent(t, "commit", 1) }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n := len(dlq.records()); n != 0 {
		t.Fatalf("dead-lettered %d records, want 0", n)
	}
	if fc.maxDelay() > 30*time.Second {
		t.Fatalf("max delay = %v, want at most 30s", fc.maxDelay())
	}
}
