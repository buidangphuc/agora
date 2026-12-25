package events_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type scriptedReturns struct {
	ret                                         store.OrderReturn
	getErr, approveErr, reapproveErr, refundErr error

	gets  int
	moves []string
}

func (s *scriptedReturns) GetReturn(context.Context, string) (store.OrderReturn, error) {
	s.gets++
	return s.ret, s.getErr
}

func (s *scriptedReturns) TransitionReturn(_ context.Context, _ string, _, to store.ReturnStatus) (store.OrderReturn, error) {
	if to == store.ReturnStatusRefunded {
		s.moves = append(s.moves, "refund")
		return s.ret, s.refundErr
	}
	s.moves = append(s.moves, "approve")
	return s.ret, s.approveErr
}

func (s *scriptedReturns) ReapproveReturn(context.Context, string, int64) (store.OrderReturn, error) {
	s.moves = append(s.moves, "reapprove")
	return s.ret, s.reapproveErr
}

func (s *scriptedReturns) ValueReturn(context.Context, string) (store.OrderReturn, error) {
	s.moves = append(s.moves, "value")
	return s.ret, nil
}

func TestDisputeRulingIsAcknowledgedParkedOrRetried(t *testing.T) {
	for _, tc := range []struct {
		name    string
		eventID string
		status  store.ReturnStatus
		returns scriptedReturns
		getErr  error
		ledger  memoryLedger

		want                ackKind
		marked              bool
		returnReads, audits int
		moves               []string
	}{
		{
			name: "a missing event id is parked before the return is read",
			want: parked,
		},
		{
			name: "an unreadable ledger is retried before the return is read", eventID: "evt-1",
			ledger: memoryLedger{readErr: errStoreDown},
			want:   retried,
		},
		{
			name: "an unreadable return is retried", eventID: "evt-1",
			returns: scriptedReturns{getErr: errStoreDown},
			want:    retried, returnReads: 1,
		},
		{
			name: "a missing order is parked", eventID: "evt-1", status: store.ReturnStatusPending,
			getErr: store.ErrOrderNotFound,
			want:   parked, returnReads: 1,
		},
		{
			name: "an unreadable order is retried", eventID: "evt-1", status: store.ReturnStatusPending,
			getErr: errStoreDown,
			want:   retried, returnReads: 1,
		},
		{
			name: "a failed approval is retried without a refund", eventID: "evt-1", status: store.ReturnStatusPending,
			returns: scriptedReturns{approveErr: errStoreDown},
			want:    retried, returnReads: 1, audits: 1, moves: []string{"approve"},
		},
		{
			name: "a rejected return that vanished is parked", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{reapproveErr: store.ErrReturnNotFound},
			want:    parked, returnReads: 1, audits: 1, moves: []string{"reapprove"},
		},
		{
			name: "a failed re-approval is retried without a refund", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{reapproveErr: errStoreDown},
			want:    retried, returnReads: 1, audits: 1, moves: []string{"reapprove"},
		},
		{
			name: "a re-approval that lost its race still refunds", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{reapproveErr: store.ErrReturnStatusConflict},
			want:    acknowledged, marked: true, returnReads: 1, audits: 1, moves: []string{"reapprove", "refund"},
		},
		{
			name: "a failed refund is retried", eventID: "evt-1", status: store.ReturnStatusApproved,
			returns: scriptedReturns{refundErr: errStoreDown},
			want:    retried, returnReads: 1, audits: 1, moves: []string{"refund"},
		},
		{
			name: "a failed ledger write after the refund is retried", eventID: "evt-1", status: store.ReturnStatusApproved,
			ledger: memoryLedger{writeErr: errStoreDown},
			want:   retried, returnReads: 1, audits: 1, moves: []string{"refund"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paidAt := time.Now()
			returns, ledger, audit := tc.returns, tc.ledger, &dAudit{}
			returns.ret = store.OrderReturn{ID: "r-1", OrderID: "o-1", Status: tc.status}
			orders := &scriptedOrders{order: store.Order{ID: "o-1", TotalAmount: orderTotal, PaidAt: &paidAt}, getErrs: []error{tc.getErr}}
			h, err := events.NewDisputeHandler(orders, &returns, auditx.NewGate(audit, quietLogger()), &ledger, quietLogger())
			if err != nil {
				t.Fatal(err)
			}

			err = h.Handle(context.Background(), buyerFavour(tc.eventID, "r-1", "o-1").record(t))

			if got := ackOf(err); got != tc.want {
				t.Fatalf("ruling was %s (%v), want %s", got, err, tc.want)
			}
			if tc.want == retried && !errors.Is(err, errStoreDown) {
				t.Errorf("err = %v, want the store error kept", err)
			}
			if marked := slices.Equal(ledger.marked, []string{disputeConsumerName + "/evt-1"}); marked != tc.marked {
				t.Errorf("processed events = %v, want marked %v", ledger.marked, tc.marked)
			}
			if returns.gets != tc.returnReads || audit.n() != tc.audits {
				t.Errorf("return reads %d, audit writes %d; want %d and %d", returns.gets, audit.n(), tc.returnReads, tc.audits)
			}
			if !slices.Equal(returns.moves, tc.moves) {
				t.Errorf("return moves = %v, want %v", returns.moves, tc.moves)
			}
		})
	}
}
