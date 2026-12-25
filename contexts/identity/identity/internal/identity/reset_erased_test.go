package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type erasedBeforeToken struct {
	*storetest.InMemoryUserRepository
}

func (erasedBeforeToken) CreateResetToken(context.Context, store.PasswordResetToken) error {
	return store.ErrNotFound
}

func TestPasswordResetOfAnAccountErasedMeanwhileAnswersLikeUnknown(t *testing.T) {
	ctx := context.Background()
	users := erasedBeforeToken{storetest.NewInMemoryUserRepository()}
	if _, err := users.Create(ctx, store.User{ID: "u-1", Username: "alice", PasswordHash: "hash"}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, users, storetest.NewInMemorySessionRepository()).WithClock(func() time.Time { return hoNow })

	unknown, err := svc.IssuePasswordReset(ctx, "nobody")
	if err != nil {
		t.Fatalf("unknown username: %v", err)
	}
	erased, err := svc.IssuePasswordReset(ctx, "alice")
	if err != nil || erased != unknown || erased == (identity.ResetIssue{}) {
		t.Errorf("reset of an account erased meanwhile = %+v, %v, want the answer to an unknown username %+v", erased, err, unknown)
	}
}
