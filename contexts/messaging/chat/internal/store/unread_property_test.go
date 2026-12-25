package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
)

func TestUnreadIsWhatTheOtherSideSentSinceTheLastRead(t *testing.T) {
	repo := store.NewPostgresChatRepository(chatDB(t))
	ctx := context.Background()
	other := map[string]string{"buyer-1": "seller-1", "seller-1": "buyer-1"}

	rapid.Check(t, func(t *rapid.T) {
		th, err := repo.GetOrCreateThread(ctx, "buyer-1", "seller-1", uuid.NewString(), "Sản phẩm", "")
		if err != nil {
			t.Fatal(err)
		}
		unread := map[string]int32{}
		for range rapid.IntRange(1, 15).Draw(t, "steps") {
			side := rapid.SampledFrom([]string{"buyer-1", "seller-1"}).Draw(t, "side")
			if rapid.Bool().Draw(t, "sends") {
				_, err = repo.SaveMessage(ctx, store.ChatMessage{ThreadID: th.ID, SenderID: side, Content: "Xin chào"})
				unread[other[side]]++
			} else {
				err = repo.MarkThreadRead(ctx, th.ID, side)
				unread[side] = 0
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := repo.GetThreadByID(ctx, th.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.UnreadCountBuyer != unread["buyer-1"] || got.UnreadCountSeller != unread["seller-1"] {
				t.Fatalf("unread of buyer %d and seller %d, want %d and %d",
					got.UnreadCountBuyer, got.UnreadCountSeller, unread["buyer-1"], unread["seller-1"])
			}
		}
	})
}
