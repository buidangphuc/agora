package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

func versionsOnTopic(t *testing.T, pool *pgxpool.Pool, shopID string) []int64 {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT payload FROM outbox_events WHERE aggregate_id = $1 ORDER BY seq`, shopID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var ev shopv1.ShopChanged
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		out = append(out, ev.GetVersion())
	}
	return out
}

func shopState(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT string_agg(shop_id || ':' || version || ':' || updated_at, ',' ORDER BY shop_id) FROM shops`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEveryShopIsAnnouncedAgain(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	const n = 250
	for i := range n {
		if _, _, err := s.Create(ctx, newShop(fmt.Sprintf("seller-%d", i), "")); err != nil {
			t.Fatal(err)
		}
	}
	before := shopState(t, pool)
	for run := 1; run <= 2; run++ {
		got, err := s.Resend(ctx)
		if err != nil || got != n {
			t.Fatalf("resend = %d, %v, want %d", got, err, n)
		}
		if rows := count(t, pool, "outbox_events"); rows != n*(run+1) {
			t.Fatalf("outbox rows = %d, want %d", rows, n*(run+1))
		}
	}
	if after := shopState(t, pool); after != before {
		t.Error("versions or times of change differ")
	}
}

func TestAChangeDuringTheResendWins(t *testing.T) {
	s, pool := open(t)
	ctx := context.Background()
	created, _, err := s.Create(ctx, newShop("seller-1", ""))
	if err != nil {
		t.Fatal(err)
	}
	outStore, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE shops SET version = 2 WHERE shop_id = $1`, created.ID); err != nil {
		t.Fatal(err)
	}
	changed := created
	changed.Version = 2
	row, err := events.Changed(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := outStore.EnqueueTx(ctx, tx, row); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Resend(ctx)
		done <- err
	}()
	select {
	case err := <-done:
		done <- err
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := versionsOnTopic(t, pool, created.ID); len(got) != 3 || got[2] != 2 {
		t.Fatalf("versions on the topic = %v, want the last to be 2", got)
	}

	if _, err := s.Change(ctx, created.ID, func(sh *shop.Shop) error { sh.ClosedByOwner = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := versionsOnTopic(t, pool, created.ID); got[len(got)-1] != 3 {
		t.Fatalf("versions on the topic = %v, want the last to be 3", got)
	}
}
