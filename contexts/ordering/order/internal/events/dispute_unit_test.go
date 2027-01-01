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
	ret             store.OrderReturn
	getErr, ruleErr error

	gets  int
	moves []string
}

func (s *scriptedReturns) GetReturn(context.Context, string) (store.OrderReturn, error) {
	s.gets++
	return s.ret, s.getErr
}

func (s *scriptedReturns) RuleReturn(context.Context, store.Ruling, time.Time) (store.OrderReturn, bool, error) {
	s.moves = append(s.moves, "rule")
	return s.ret, s.ruleErr == nil, s.ruleErr
}

func (s *scriptedReturns) OrderCancelledOf(context.Context, string) (bool, error) {
	return false, nil
}

func TestDisputeRulingIsAcknowledgedParkedOrRetried(t *testing.T) {
	for _, tc := range []struct {
		name    string
		eventID string
		status  store.ReturnStatus
		returns scriptedReturns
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
			name: "a cancel that wins after the audit entry is acknowledged", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{ruleErr: store.ErrOrderCancelled},
			want:    acknowledged, marked: true, returnReads: 1, audits: 1, moves: []string{"rule"},
		},
		{
			name: "a rejected return that vanished is parked", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{ruleErr: store.ErrReturnNotFound},
			want:    parked, returnReads: 1, audits: 1, moves: []string{"rule"},
		},
		{
			name: "a rejected return that no longer fits is parked", eventID: "evt-1", status: store.ReturnStatusRejected,
			returns: scriptedReturns{ruleErr: store.ErrNoReturnableRemainder},
			want:    parked, returnReads: 1, audits: 1, moves: []string{"rule"},
		},
		{
			name: "a failed ruling is retried", eventID: "evt-1", status: store.ReturnStatusApproved,
			returns: scriptedReturns{ruleErr: errStoreDown},
			want:    retried, returnReads: 1, audits: 1, moves: []string{"rule"},
		},
		{
			name: "a failed ledger write after the refund is retried", eventID: "evt-1", status: store.ReturnStatusApproved,
			ledger: memoryLedger{writeErr: errStoreDown},
			want:   retried, returnReads: 1, audits: 1, moves: []string{"rule"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			returns, ledger, audit := tc.returns, tc.ledger, &dAudit{}
			returns.ret = store.OrderReturn{ID: "r-1", OrderID: "o-1", Status: tc.status}
			h, err := events.NewDisputeHandler(&returns, auditx.NewGate(audit, quietLogger()), &ledger, quietLogger())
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
