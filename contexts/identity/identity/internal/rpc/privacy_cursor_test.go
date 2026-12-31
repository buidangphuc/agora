package rpc_test

import (
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestPrivacyListTellsABadCursorByItsSentinel(t *testing.T) {
	h, repo := newPrivacy(t, discardLogger())
	repo.failList = fmt.Errorf("page: %w", store.ErrInvalidCursor)
	_, err := h.ListMyConsents(privCtx("u-9"), &identityv1.ListMyConsentsRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
}
