package rpc_test

import (
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestRecordConsentOfAnErasedAccountIsNotFound(t *testing.T) {
	h, repo := newPrivacy(t, slog.New(slog.DiscardHandler))
	repo.failApp = store.ErrNotFound
	_, err := h.RecordConsent(privCtx("u-gone"), &identityv1.RecordConsentRequest{Records: []*identityv1.ConsentRecord{rec(pAnalytics, true, "v1", "banner")}})
	if status.Code(err) != codes.NotFound {
		t.Errorf("RecordConsent for an erased account = %v, want NotFound", err)
	}
}
