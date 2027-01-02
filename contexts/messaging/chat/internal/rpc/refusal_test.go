package rpc_test

import (
	"maps"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

func wantReason(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code {
		t.Errorf("code = %v (%v), want %v", st.Code(), err, code)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetDomain() != "chat" || info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
				t.Errorf("info = %v, want %s %v", info, reason, metadata)
			}
			return
		}
	}
	t.Errorf("%v has no ErrorInfo, want %s", err, reason)
}

func TestARefusedChatCallNamesItsReason(t *testing.T) {
	h, _ := setup(t)
	threadID := newThread(t, h, "buyer-1", "seller-1", "l-1")
	send := func(req *chatv1.SendMessageRequest) error {
		req.ThreadId = threadID
		_, err := h.SendMessage(userCtx("buyer-1"), req)
		return err
	}
	wantReason(t, send(&chatv1.SendMessageRequest{}), codes.InvalidArgument, "CHAT_MESSAGE_EMPTY", nil)
	wantReason(t, send(&chatv1.SendMessageRequest{Content: strings.Repeat("ạ", 4001)}), codes.InvalidArgument, "CHAT_MESSAGE_LENGTH", map[string]string{"max": "4000"})
	wantReason(t, send(&chatv1.SendMessageRequest{Content: "x", Payload: `{"k":1}`}), codes.InvalidArgument, "CHAT_PAYLOAD_REFUSED", nil)
	_, err := h.GetOrCreateThread(userCtx("seller-1"), &chatv1.GetOrCreateThreadRequest{SellerId: "seller-1", ListingId: "l-1"})
	wantReason(t, err, codes.InvalidArgument, "CHAT_OWN_SHOP", nil)
	_, err = h.GetOrCreateThread(userCtx("buyer-1"), &chatv1.GetOrCreateThreadRequest{SellerId: "seller-2", ListingId: "l-1"})
	wantReason(t, err, codes.InvalidArgument, "CHAT_SELLER_NOT_OF_LISTING", nil)
}
