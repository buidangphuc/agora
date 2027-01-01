package store_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var transferSeq atomic.Int64

func nextTransferCode() string { return fmt.Sprintf("AGR%012d", transferSeq.Add(1)) }

func approves() store.PayoutDecision {
	return store.PayoutDecision{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED, TransferCode: nextTransferCode(), ActorFP: "resolver-fp"}
}

func rejects() store.PayoutDecision {
	return store.PayoutDecision{
		Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, ActorFP: "resolver-fp",
		RejectReason: paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER,
	}
}

func completes() store.PayoutDecision {
	return store.PayoutDecision{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED, ActorFP: "resolver-fp"}
}

func fails(why paymentv1.PayoutFailure) store.PayoutDecision {
	return store.PayoutDecision{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED, Failure: why, ActorFP: "resolver-fp"}
}

func completePayout(t *testing.T, repo store.WalletRepository, id string) store.PayoutRequest {
	t.Helper()
	if _, err := repo.ResolvePayoutTx(context.Background(), id, approves()); err != nil {
		t.Fatalf("approve %s: %v", id, err)
	}
	out, err := repo.ResolvePayoutTx(context.Background(), id, completes())
	if err != nil {
		t.Fatalf("complete %s: %v", id, err)
	}
	return out.PayoutRequest
}
