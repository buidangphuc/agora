package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store/storetest"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

type unreadableRepo struct {
	store.KycRepository
	err error
}

func (r *unreadableRepo) GetLatestByUser(context.Context, string) (*store.Submission, error) {
	return nil, r.err
}

func (r *unreadableRepo) LatestStatuses(context.Context, []string) (map[string]store.Status, error) {
	return nil, r.err
}

func newUnreadable(t *testing.T, err error) *kycEnv {
	t.Helper()
	e := newKyc(t)
	e.serveWith(&unreadableRepo{KycRepository: storetest.NewInMemoryKycRepo(), err: err}, e.objs)
	return e
}

func TestStatusReadFailureIsNeverNotSubmitted(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want codes.Code
	}{
		"database down": {errors.New("db down"), codes.Internal},
		"timeout":       {context.DeadlineExceeded, codes.DeadlineExceeded},
	} {
		for caller, ctx := range map[string]context.Context{
			"owner":   buyer("seller_1"),
			"admin":   admin("adm"),
			"service": ctxAs("payment", "service", "verification.read"),
		} {
			t.Run(name+"/"+caller, func(t *testing.T) {
				e := newUnreadable(t, tc.err)
				r, err := e.h.GetVerificationStatus(ctx, &verificationv1.GetVerificationStatusRequest{UserId: "seller_1"})
				wantCode(t, err, tc.want)
				if r != nil {
					t.Fatalf("response = %v, want none", r)
				}
			})
		}
	}
}

func TestStatusWithoutASubmissionIsNotSubmitted(t *testing.T) {
	e := newUnreadable(t, store.ErrNotFound)
	if got := e.status(buyer("seller_1"), "").GetStatus(); got != stNotSubmit {
		t.Fatalf("status = %v, want NOT_SUBMITTED", got)
	}
}

func TestBadgeReadFailureIsNeverAnUnverifiedBadge(t *testing.T) {
	e := newUnreadable(t, errors.New("db down"))
	r, err := e.badges(anonymous(), "seller_1")
	wantInternal(t, err)
	if r != nil {
		t.Fatalf("response = %v, want none", r)
	}
}
