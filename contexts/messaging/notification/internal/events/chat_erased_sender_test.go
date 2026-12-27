package events_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
)

func TestAMessageAfterTheErasureOfItsSenderIsNeutral(t *testing.T) {
	pool := newDB(t)
	if _, err := store.NewEraser(pool).Erase(context.Background(), "seller-1"); err != nil {
		t.Fatalf("erase: %v", err)
	}
	h := events.NewChatHandler(pool, &fakeNames{name: "Nhà Sách An Nhiên"}, nil)

	mustDeliver(t, h, chatEnvelope(t, "evt-late", sellerReply()))

	n := one(t, pool, "buyer-1")
	if n.GetTitle() != "Tin nhắn mới" || n.GetBody() != "Nội dung đã bị xoá" {
		t.Errorf("notice = %q / %q, want the neutral texts", n.GetTitle(), n.GetBody())
	}
	var withActor int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE actor_id IS NOT NULL`).Scan(&withActor); err != nil {
		t.Fatal(err)
	}
	if withActor != 0 {
		t.Errorf("notices with an actor = %d, want 0", withActor)
	}
}

func TestMessagesDuringTheErasureOfTheirSenderAreNeutral(t *testing.T) {
	pool := newDB(t)
	h := events.NewChatHandler(pool, &fakeNames{name: "Nhà Sách An Nhiên"}, nil)
	var raws [][]byte
	for i := range 20 {
		raws = append(raws, chatEnvelope(t, fmt.Sprintf("evt-%d", i), sellerReply()))
	}

	errs := make(chan error, len(raws)+1)
	var wg sync.WaitGroup
	for i, raw := range raws {
		if i == len(raws)/2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := store.NewEraser(pool).Erase(context.Background(), "seller-1")
				errs <- err
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- deliver(h, raw)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	got := notificationsOf(t, pool, "buyer-1")
	if len(got) != len(raws) {
		t.Fatalf("notices = %d, want %d", len(got), len(raws))
	}
	for _, n := range got {
		if strings.Contains(n.GetTitle(), "An Nhiên") || n.GetBody() != "Nội dung đã bị xoá" {
			t.Fatalf("notice keeps the sender: %q / %q", n.GetTitle(), n.GetBody())
		}
	}
}

func TestAMessageBeforeTheErasureOfItsSenderBecomesNeutral(t *testing.T) {
	pool := newDB(t)
	h := events.NewChatHandler(pool, &fakeNames{name: "Nhà Sách An Nhiên"}, nil)
	mustDeliver(t, h, chatEnvelope(t, "evt-early", sellerReply()))

	if _, err := store.NewEraser(pool).Erase(context.Background(), "seller-1"); err != nil {
		t.Fatalf("erase: %v", err)
	}

	n := one(t, pool, "buyer-1")
	if n.GetTitle() != "Tin nhắn mới" || n.GetBody() != "Nội dung đã bị xoá" {
		t.Errorf("notice = %q / %q, want the neutral texts", n.GetTitle(), n.GetBody())
	}
}
