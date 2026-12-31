package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestAMessageTypeSurvivesTheStore(t *testing.T) {
	ctx := t.Context()
	repo := store.NewPostgresChatRepository(openPool(t, testkit.MigratedDB(t).App))
	thread, err := repo.GetOrCreateThread(ctx, "buyer-kind", "seller-kind", "listing-kind", "Item", "")
	if err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	const card = chatv1.MessageType_MESSAGE_TYPE_LISTING_CARD
	send(t, repo, thread.ID, "buyer-kind", "Buyer", "look at this", card, "")

	listed, _, err := repo.GetThreadMessages(ctx, thread.ID, 0, 10)
	if err != nil || len(listed) != 1 || listed[0].MessageType != card {
		t.Errorf("messages = %+v, err %v, want one %v", listed, err, card)
	}
	found, _, err := repo.SearchMessages(ctx, "buyer-kind", "look", 0, 10)
	if err != nil || len(found) != 1 || found[0].MessageType != card {
		t.Errorf("search = %+v, err %v, want one %v", found, err, card)
	}
}
