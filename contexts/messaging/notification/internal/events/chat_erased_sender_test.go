package events_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func requireErasedSender(t *testing.T, n *notificationv1.Notification) {
	t.Helper()
	want := &notificationv1.NotificationParams{SenderErased: proto.Bool(true)}
	if n.GetCode() != chatCode || !proto.Equal(n.GetParams(), want) || n.GetTitle() != "" || n.GetBody() != "" {
		t.Fatalf("notice = %v, want code %v with only sender_erased", n, chatCode)
	}
}

func TestAMessageAfterTheErasureOfItsSenderIsNeutral(t *testing.T) {
	pool := newDB(t)
	if _, err := store.NewEraser(pool).Erase(context.Background(), "seller-1"); err != nil {
		t.Fatalf("erase: %v", err)
	}
	h := events.NewChatHandler(pool, &fakeNames{name: "Nhà Sách An Nhiên"}, nil)

	mustDeliver(t, h, chatEnvelope(t, "evt-late", sellerReply()))

	n := one(t, pool, "buyer-1")
	requireErasedSender(t, n)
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
		requireErasedSender(t, n)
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
	requireErasedSender(t, n)
}
