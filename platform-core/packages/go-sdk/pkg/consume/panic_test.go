package consume

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

const panicKey = "user-4242"

func panicKeyFetch(count int) kgo.Fetches {
	f := fetchOf("orders", span{partition: 0, from: 0, count: count})
	for _, r := range f[0].Topics[0].Partitions[0].Records {
		r.Key = []byte(panicKey)
	}
	return f
}

func dlqHeader(r *kgo.Record, key string) string {
	for _, h := range r.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestHandlerPanicIsDeadLettered(t *testing.T) {
	client := newFakeClient(panicKeyFetch(2))
	dlq := &recordingDLQ{}
	logs := &syncBuffer{}
	opts := fastOpts()
	opts.Logger = slog.New(slog.NewTextHandler(logs, nil))
	var mu sync.Mutex
	calls := map[int64]int{}
	c, err := newConsumer(client, "g", func(_ context.Context, r Record) error {
		mu.Lock()
		calls[r.Offset]++
		mu.Unlock()
		if r.Offset == 0 {
			panic(fmt.Sprintf("boom on %s", panicKey))
		}
		return nil
	}, dlq, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := runUntil(t, c.Run, func() { client.waitForEvent(t, "commit", 1) }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	recs := dlq.records()
	if len(recs) != 1 {
		t.Fatalf("dlq records = %d, want 1", len(recs))
	}
	if msg := dlqHeader(recs[0], kafkax.HeaderDLQError); !strings.Contains(msg, "panic") || strings.Contains(msg, panicKey) {
		t.Fatalf("dlq error header = %q, want a panic mention without the raw key", msg)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls[0] != 1 || calls[1] != 1 {
		t.Fatalf("handler calls = %v, want 1 for the panicking record and 1 for the next", calls)
	}
	if out := logs.String(); !strings.Contains(out, "handler panicked") || strings.Contains(out, panicKey) {
		t.Fatalf("logs = %q, want a panic line without the raw key", out)
	}
}

func TestBatchHandlerPanicIsDeadLettered(t *testing.T) {
	client := newFakeClient(panicKeyFetch(3))
	dlq := &recordingDLQ{}
	logs := &syncBuffer{}
	opts := fastBatchOpts()
	opts.Logger = slog.New(slog.NewTextHandler(logs, nil))
	calls := 0
	c, err := newBatchConsumer(client, "g", func(context.Context, []Record) error {
		calls++
		panic(fmt.Sprintf("boom on %s", panicKey))
	}, dlq, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := runUntil(t, c.Run, func() { client.waitForEvent(t, "commit", 1) }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	recs := dlq.records()
	if len(recs) != 3 {
		t.Fatalf("dlq records = %d, want the 3 records of the batch", len(recs))
	}
	for _, r := range recs {
		if msg := dlqHeader(r, kafkax.HeaderDLQError); !strings.Contains(msg, "panic") || strings.Contains(msg, panicKey) {
			t.Fatalf("dlq error header = %q, want a panic mention without the raw key", msg)
		}
	}
	if calls != 1 {
		t.Fatalf("handler calls = %d, want 1 (a panic is not retried)", calls)
	}
	if out := logs.String(); strings.Contains(out, panicKey) {
		t.Fatalf("logs contain the raw key: %q", out)
	}
}
