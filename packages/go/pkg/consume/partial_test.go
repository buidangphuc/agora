package consume

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
)

func TestPartialErrorDeadLettersOnlyTheNamedRecords(t *testing.T) {
	fc := newFakeClient(keyedFetch("a-1", "b-2"))
	buf := &syncBuf{}
	dlq := &recordingDLQ{}
	o := fastBatchOpts()
	o.Logger = jsonLogger(buf)
	o.KeyFP = fingerprinter(t, "s3cret")
	calls := 0
	c, err := newBatchConsumer(fc, "g", func(context.Context, []Record) error {
		calls++
		return fmt.Errorf("batch: %w", PartialError{{Index: 1, Err: errors.New("cannot decode b-2")}})
	}, dlq, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := runUntil(t, c.Run, func() { fc.waitForEvent(t, "commit", 1) }); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if calls != 1 {
		t.Fatalf("handler calls = %d, want 1", calls)
	}
	recs := dlq.records()
	if len(recs) != 1 || string(recs[0].Key) != "b-2" {
		t.Fatalf("dlq records = %v, want only the record of key b-2", recs)
	}
	hs := headerMap(recs[0])
	fp := wantFP("s3cret", "b-2")
	if got := hs[kafkax.HeaderDLQError]; strings.Contains(got, "b-2") || !strings.Contains(got, fp) {
		t.Errorf("dlq-error = %q, want the fingerprint %s in place of the key", got, fp)
	}
	if hs[kafkax.HeaderDLQSourceGroup] != "g" || hs[kafkax.HeaderDLQSourceTopic] != "orders" {
		t.Errorf("headers = %v, want the source topic and group", hs)
	}
	if strings.Contains(buf.String(), "b-2") {
		t.Errorf("log output contains the raw key:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), fp) {
		t.Errorf("log output lacks key_fp %s:\n%s", fp, buf.String())
	}
	if _, commits := fc.snapshot(); len(commits) != 1 {
		t.Errorf("commits = %d, want 1", len(commits))
	}
}

func TestPartialErrorDeadLetterFailureCommitsNothing(t *testing.T) {
	boom := errors.New("not authorized for b-2")
	fc := newFakeClient(keyedFetch("a-1", "b-2"))
	calls := 0
	c, err := newBatchConsumer(fc, "g", func(context.Context, []Record) error {
		calls++
		return PartialError{{Index: 1, Err: errors.New("cannot decode")}}
	}, &recordingDLQ{err: boom}, fastBatchOpts())
	if err != nil {
		t.Fatal(err)
	}

	err = c.Run(context.Background())

	if !errors.Is(err, boom) {
		t.Fatalf("Run = %v, want the dead-letter error", err)
	}
	if strings.Contains(err.Error(), "b-2") {
		t.Errorf("returned error contains the raw key: %v", err)
	}
	if calls != 1 {
		t.Errorf("handler calls = %d, want 1", calls)
	}
	if _, commits := fc.snapshot(); len(commits) != 0 {
		t.Errorf("commits = %d, want 0", len(commits))
	}
}

func TestPartialErrorOutsideTheBatchDeadLettersAll(t *testing.T) {
	for _, index := range []int{5, 2, -1} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			dlq := &recordingDLQ{}
			c, fc := scriptedBatch(t, func(context.Context, []Record) error {
				return PartialError{{Index: index, Err: errors.New("cannot decode")}}
			}, dlq)
			if err := runUntil(t, c.Run, func() { fc.waitForEvent(t, "commit", 1) }); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := len(dlq.records()); got != 2 {
				t.Fatalf("dlq records = %d, want the whole batch of 2", got)
			}
		})
	}
}
