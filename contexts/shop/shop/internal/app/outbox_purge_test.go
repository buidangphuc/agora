package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/app"
)

func TestSentEventsLeaveTheOutbox(t *testing.T) {
	// scenario: Shop events: Sent ones are not kept
	url := testkit.MigratedDB(t).App
	conn := migDial(t, url)
	if _, err := conn.Exec(context.Background(), `INSERT INTO outbox_events
		(event_id, aggregate_type, aggregate_id, event_type, payload, status, published_at) VALUES
		('old', 'shop', 'a', 'platform.shop.v1.ShopErased', '', 'published', now() - interval '8 days'),
		('recent', 'shop', 'b', 'platform.shop.v1.ShopErased', '', 'published', now() - interval '6 days')`); err != nil {
		t.Fatal(err)
	}
	left := func(id string) (n int) {
		if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events WHERE event_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, settings(testkit.FreePort(t), url)) }()
	defer func() {
		cancel()
		<-done
	}()

	deadline := time.Now().Add(20 * time.Second)
	for left("old") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("an event sent 8 days ago is still in the outbox")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := left("recent"); n != 1 {
		t.Fatalf("an event sent 6 days ago: %d rows, want 1", n)
	}
}
