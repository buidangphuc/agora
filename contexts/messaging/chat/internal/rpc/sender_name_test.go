package rpc_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/chat"
	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/rpc"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

type fakeNames map[string]string

func (f fakeNames) DisplayName(_ context.Context, userID string) string { return f[userID] }

func TestSendMessageStoresTheDisplayName(t *testing.T) {
	repo, logger := newFakeRepo(), slog.New(slog.DiscardHandler)
	h, err := rpc.NewHandler(chat.NewService(repo, newFakeOwners(), logger), fakeNames{"buyer-named": "An"}, logger)
	if err != nil {
		t.Fatal(err)
	}
	for sender, want := range map[string]string{"buyer-named": "An", "buyer-without-a-name": "Người dùng"} {
		threadID := newThread(t, h, sender, "seller-1", "l-1")
		res, err := h.SendMessage(userCtx(sender), &chatv1.SendMessageRequest{ThreadId: threadID, Content: "hi"})
		if err != nil {
			t.Fatal(err)
		}
		stored := repo.storedMessages(threadID)
		if len(stored) != 1 || stored[0].SenderName != want || res.GetMessage().GetSenderName() != want {
			t.Errorf("%s: stored %+v, want the sender name %q", sender, stored, want)
		}
	}
}
