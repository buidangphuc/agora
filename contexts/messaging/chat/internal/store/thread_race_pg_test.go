package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func inParallel(n int, call func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			call(i)
		})
	}
	close(start)
	wg.Wait()
}

func TestParallelRequestsForOneConversationShareOneThread(t *testing.T) {
	pool := chatDB(t)
	repo := store.NewPostgresChatRepository(pool)
	ctx := context.Background()
	const callers = 20
	ids, errs := make([]string, callers), make([]error, callers)
	inParallel(callers, func(i int) {
		th, err := repo.GetOrCreateThread(ctx, "buyer-1", "seller-1", "listing-1", "Sản phẩm", "")
		ids[i], errs[i] = th.ID, err
	})
	for i := range callers {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Fatalf("caller %d got thread %q, caller 0 got %q", i, ids[i], ids[0])
		}
	}
	if n := countRows(t, pool, "chat_threads"); n != 1 {
		t.Fatalf("%d threads stored, want 1", n)
	}
	if _, err := repo.SaveMessage(ctx, store.ChatMessage{ThreadID: ids[0], SenderID: "buyer-1", Content: "Chào shop"}); err != nil {
		t.Fatalf("a message on the shared thread: %v", err)
	}
}

func TestParallelMessagesAreAllCountedUnread(t *testing.T) {
	pool := chatDB(t)
	repo := store.NewPostgresChatRepository(pool, store.WithMessageOutbox(func(_ context.Context, m store.ChatMessage) (outbox.Row, error) {
		return rowFor(m), nil
	}))
	ctx := context.Background()
	th, err := repo.GetOrCreateThread(ctx, "buyer-1", "seller-1", "listing-1", "Sản phẩm", "")
	if err != nil {
		t.Fatal(err)
	}
	const messages = 20
	errs := make([]error, messages)
	inParallel(messages, func(i int) {
		_, errs[i] = repo.SaveMessage(ctx, store.ChatMessage{ThreadID: th.ID, SenderID: "buyer-1", Content: "Chào shop", RecipientID: "seller-1"})
	})
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.GetThreadByID(ctx, th.ID)
	if err != nil || got.UnreadCountSeller != messages || got.UnreadCountBuyer != 0 {
		t.Fatalf("unread of the seller %d, of the buyer %d, err %v, want %d and 0", got.UnreadCountSeller, got.UnreadCountBuyer, err, messages)
	}
	if n := countRows(t, pool, store.OutboxTable); n != messages {
		t.Fatalf("%d events queued, want %d", n, messages)
	}
}
