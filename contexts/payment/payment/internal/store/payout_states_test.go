package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	does   = "does it"
	repeat = "repeat"
)

var errChanged, errBack = store.ErrPayoutStateChanged, store.ErrPayoutMoneyIsBack

var payoutStates = []struct {
	name  string
	path  func() []store.PayoutDecision
	cells [5]any
}{
	{
		"PENDING", func() []store.PayoutDecision { return nil },
		[5]any{does, does, errChanged, errChanged, errChanged},
	},
	{
		"PROCESSING", func() []store.PayoutDecision { return []store.PayoutDecision{approves()} },
		[5]any{repeat, errChanged, does, does, errChanged},
	},
	{
		"COMPLETED", func() []store.PayoutDecision { return []store.PayoutDecision{approves(), completes()} },
		[5]any{errChanged, errChanged, repeat, errChanged, does},
	},
	{
		"REJECTED", func() []store.PayoutDecision { return []store.PayoutDecision{rejects()} },
		[5]any{errChanged, repeat, errChanged, errChanged, errChanged},
	},
	{"FAILED NOT_SENT", func() []store.PayoutDecision {
		return []store.PayoutDecision{approves(), fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_NOT_SENT)}
	}, [5]any{errChanged, errChanged, errBack, repeat, repeat}},
	{"FAILED RETURNED_BY_BANK", func() []store.PayoutDecision {
		return []store.PayoutDecision{approves(), completes(), fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK)}
	}, [5]any{errChanged, errChanged, errChanged, repeat, repeat}},
}

func payoutCalls() [5]store.PayoutDecision {
	return [5]store.PayoutDecision{
		approves(), rejects(), completes(),
		fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_BANK_REFUSED),
		fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK),
	}
}

var statusAfter = map[paymentv1.PayoutOutcome]store.PayoutStatus{
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED:  store.PayoutStatusProcessing,
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED:  store.PayoutStatusRejected,
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED: store.PayoutStatusCompleted,
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED:    store.PayoutStatusFailed,
}

func wantStep(t *testing.T, cell any, before, after store.PayoutRequest, d store.PayoutDecision, repeated bool, err error) {
	t.Helper()
	if want, refused := cell.(error); refused {
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if repeated != (cell == repeat) {
		t.Fatalf("repeat = %t, want %s", repeated, cell)
	}
	if repeated {
		if after.Status != before.Status || after.Version != before.Version || after.TransferCode != before.TransferCode || after.Failure != before.Failure || after.RejectReason != before.RejectReason {
			t.Fatalf("a repeat changed the row: %+v -> %+v", before, after)
		}
		return
	}
	if after.Status != statusAfter[d.Outcome] || after.Version != before.Version+1 || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("step = %+v, want status %v version %d", after, statusAfter[d.Outcome], before.Version+1)
	}
	code := before.TransferCode + d.TransferCode
	if after.TransferCode != code || after.Failure != d.Failure || after.RejectReason != d.RejectReason {
		t.Fatalf("facts = %q %v %v", after.TransferCode, after.Failure, after.RejectReason)
	}
	approved := d.Outcome == paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED
	if approved && (after.ApprovedBy != d.ActorFP || after.ApprovedAt.IsZero() || !after.ResolvedAt.IsZero()) {
		t.Fatalf("approval = %+v", after)
	}
	if !approved && (after.ResolvedBy != d.ActorFP || after.ResolvedAt.IsZero() || after.ApprovedAt != before.ApprovedAt) {
		t.Fatalf("final step = %+v", after)
	}
	paid := d.Outcome == paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED
	if paid && after.PaidAt.IsZero() || !paid && after.PaidAt != before.PaidAt {
		t.Fatalf("paid_at = %v", after.PaidAt)
	}
}

func TestTheTableOfAPayout(t *testing.T) {
	names := [5]string{"APPROVED", "REJECTED", "COMPLETED", "FAILED", "FAILED RETURNED_BY_BANK"}

	t.Run("NextPayout", func(t *testing.T) {
		for _, state := range payoutStates {
			cur := store.PayoutRequest{ID: "p", Status: store.PayoutStatusPending, Version: 1}
			at := time.Now().Add(-time.Hour)
			for _, d := range state.path() {
				next, _, err := store.NextPayout(cur, d, at)
				if err != nil {
					t.Fatalf("reach %s: %v", state.name, err)
				}
				cur, at = next, at.Add(time.Second)
			}
			for i, d := range payoutCalls() {
				t.Run(state.name+" "+names[i], func(t *testing.T) {
					next, repeated, err := store.NextPayout(cur, d, time.Now())
					wantStep(t, state.cells[i], cur, next, d, repeated, err)
				})
			}
		}
	})

	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedSaleOf(t, s, "S", "o-table", 1_000_000)
		for _, state := range payoutStates {
			for i := range names {
				t.Run(state.name+" "+names[i], func(t *testing.T) {
					cur, err := s.wallets.RequestPayoutTx(ctx, payoutReq("S", state.name+names[i], 1000))
					if err != nil {
						t.Fatal(err)
					}
					for _, d := range state.path() {
						if _, err := s.wallets.ResolvePayoutTx(ctx, cur.ID, d); err != nil {
							t.Fatalf("reach %s: %v", state.name, err)
						}
					}
					if cur, err = s.wallets.GetPayoutRequest(ctx, cur.ID); err != nil {
						t.Fatal(err)
					}
					d := payoutCalls()[i]
					got, err := s.wallets.ResolvePayoutTx(ctx, cur.ID, d)
					wantStep(t, state.cells[i], cur, got.PayoutRequest, d, got.AlreadyResolved, err)
				})
			}
		}
	})
}
