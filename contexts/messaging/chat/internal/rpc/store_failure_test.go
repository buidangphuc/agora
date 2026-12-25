package rpc_test

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/rpc"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

func TestAStoreFailureOnAnyChatRPCIsAMaskedInternalError(t *testing.T) {
	cause := errors.New(`pq: relation "chat_messages" does not exist`)
	read := func(h *rpc.Handler) (bool, error) {
		res, err := h.GetThreadMessages(userCtx("buyer-1"), &chatv1.GetThreadMessagesRequest{ThreadId: "t-1"})
		return res != nil, err
	}
	send := func(h *rpc.Handler) (bool, error) {
		res, err := h.SendMessage(userCtx("buyer-1"), &chatv1.SendMessageRequest{ThreadId: "t-1", Content: "x"})
		return res != nil, err
	}
	markRead := func(h *rpc.Handler) (bool, error) {
		res, err := h.MarkThreadRead(userCtx("buyer-1"), &chatv1.MarkThreadReadRequest{ThreadId: "t-1"})
		return res != nil, err
	}
	search := func(h *rpc.Handler) (bool, error) {
		res, err := h.SearchMessages(userCtx("buyer-1"), &chatv1.SearchMessagesRequest{Query: "m"})
		return res != nil, err
	}
	create := func(h *rpc.Handler) (bool, error) {
		res, err := h.GetOrCreateThread(userCtx("buyer-1"), &chatv1.GetOrCreateThreadRequest{SellerId: "seller-1", ListingId: "l-1"})
		return res != nil, err
	}
	for _, tc := range []struct {
		name string
		fail func(*fakeRepo)
		call func(*rpc.Handler) (bool, error)
	}{
		{"thread lookup in GetThreadMessages", func(r *fakeRepo) { r.failThread = cause }, read},
		{"thread lookup in SendMessage", func(r *fakeRepo) { r.failThread = cause }, send},
		{"thread lookup in MarkThreadRead", func(r *fakeRepo) { r.failThread = cause }, markRead},
		{"message read", func(r *fakeRepo) { r.failMsgs = cause }, read},
		{"message save", func(r *fakeRepo) { r.failSave = cause }, send},
		{"unread reset", func(r *fakeRepo) { r.failRead = cause }, markRead},
		{"message search", func(r *fakeRepo) { r.failSearch = cause }, search},
		{"thread create", func(r *fakeRepo) { r.failCreate = cause }, create},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, repo := setup(t)
			seedMessageThread(repo, 1)
			if _, err := tc.call(h); err != nil {
				t.Fatalf("before the failure: %v", err)
			}
			tc.fail(repo)
			answered, err := tc.call(h)
			if st := status.Convert(err); st.Code() != codes.Internal || st.Message() != "internal error" {
				t.Fatalf("status = %v %q, want Internal %q", st.Code(), st.Message(), "internal error")
			}
			if answered {
				t.Fatal("a response came with the failure")
			}
		})
	}
}
