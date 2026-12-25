package outbox_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func insertRow(t *testing.T, pool *pgxpool.Pool, id, topic, status, errText string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO `+table+`
		(event_id, aggregate_type, aggregate_id, event_type, payload, topic, status, attempts, error)
		VALUES ($1, 'Agg', 'agg-' || $1, 'T', 'x', NULLIF($2, ''), $3, 3, NULLIF($4, ''))`, id, topic, status, errText); err != nil {
		t.Fatal(err)
	}
}

func parkedIDs(rows []outbox.ParkedRow) []string {
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.EventID)
	}
	return ids
}

func TestListParkedReturnsMatchingRowsOldestFirst(t *testing.T) {
	ctx := context.Background()
	pool, s := newStore(t)
	insertRow(t, pool, "p3", "orders", "failed", "kafka: message too large")
	insertRow(t, pool, "done", "orders", "published", "")
	insertRow(t, pool, "p1", "orders", "failed", "kafka: corrupt message")
	insertRow(t, pool, "wait", "orders", "pending", "kafka: message too large")
	insertRow(t, pool, "p2", "", "failed", "kafka: message too large")

	for name, tc := range map[string]struct {
		filter outbox.RequeueFilter
		limit  int
		want   []string
		count  int64
	}{
		"all":      {outbox.RequeueFilter{}, 10, []string{"p3", "p1", "p2"}, 3},
		"limit":    {outbox.RequeueFilter{}, 2, []string{"p3", "p1"}, 3},
		"topic":    {outbox.RequeueFilter{Topic: "orders"}, 10, []string{"p3", "p1"}, 2},
		"error":    {outbox.RequeueFilter{ErrorContains: "too large"}, 10, []string{"p3", "p2"}, 2},
		"event id": {outbox.RequeueFilter{EventID: "p1"}, 10, []string{"p1"}, 1},
		"pending":  {outbox.RequeueFilter{EventID: "wait"}, 10, []string{}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			rows, err := s.ListParked(ctx, tc.filter, tc.limit)
			if err != nil || !slices.Equal(parkedIDs(rows), tc.want) {
				t.Fatalf("ListParked = %v, %v; want %v", parkedIDs(rows), err, tc.want)
			}
			if n, err := s.CountParked(ctx, tc.filter); err != nil || n != tc.count {
				t.Fatalf("CountParked = %d, %v; want %d", n, err, tc.count)
			}
		})
	}

	rows, err := s.ListParked(ctx, outbox.RequeueFilter{EventID: "p3"}, 1)
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListParked = %v, %v", rows, err)
	}
	got := rows[0]
	if time.Since(got.CreatedAt) > time.Hour {
		t.Fatalf("CreatedAt = %v", got.CreatedAt)
	}
	got.CreatedAt = time.Time{}
	if want := (outbox.ParkedRow{EventID: "p3", Topic: "orders", EventType: "T", Attempts: 3, Error: "kafka: message too large"}); got != want {
		t.Fatalf("row = %+v, want %+v", got, want)
	}
	if _, err := s.ListParked(ctx, outbox.RequeueFilter{}, 0); err == nil {
		t.Fatal("limit 0 accepted")
	}
}

func TestRequeueParkedByEventIDLeavesABackingOffRow(t *testing.T) {
	ctx := context.Background()
	pool, s := newStore(t)
	insertRow(t, pool, "parked", "orders", "failed", "kafka: message too large")
	insertRow(t, pool, "other", "orders", "failed", "kafka: message too large")
	insertRow(t, pool, "wait", "orders", "pending", "broker down")

	if n, err := s.RequeueParked(ctx, outbox.RequeueFilter{EventID: "wait"}); err != nil || n != 0 {
		t.Fatalf("requeue of a backing-off row = %d, %v; want 0", n, err)
	}
	if n, err := s.RequeueParked(ctx, outbox.RequeueFilter{EventID: "parked"}); err != nil || n != 1 {
		t.Fatalf("requeue = %d, %v; want 1", n, err)
	}
	if rows, err := s.ListParked(ctx, outbox.RequeueFilter{}, 10); err != nil || !slices.Equal(parkedIDs(rows), []string{"other"}) {
		t.Fatalf("still parked = %v, %v; want [other]", parkedIDs(rows), err)
	}
}
