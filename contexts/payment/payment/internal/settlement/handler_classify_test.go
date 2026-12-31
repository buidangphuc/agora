package settlement_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type scriptedApplier struct {
	err   error
	calls []string
}

func (a *scriptedApplier) record(format string, args ...any) error {
	a.calls = append(a.calls, fmt.Sprintf(format, args...))
	return a.err
}

func (a *scriptedApplier) MoveUndoCash(_ context.Context, undoID string, state orderv1.UndoMoneyState) error {
	return a.record("cash %s %s", undoID, state)
}

func (a *scriptedApplier) CreditSettlementWithBreakdown(_ context.Context, orderID, sellerID string, total int64, b payment.Breakdown) error {
	return a.record("breakdown %s %s %d items=%d shipping=%d shop=%d platform=%d",
		orderID, sellerID, total, b.ItemsSubtotal, b.ShippingFee, b.ShopDiscount, b.PlatformDiscount)
}

func (a *scriptedApplier) BookUndo(_ context.Context, in store.UndoAsked) error {
	return a.record("undo %s", in.Undo.ID)
}

func wantCalls(t *testing.T, a *scriptedApplier, want ...string) {
	t.Helper()
	if !slices.Equal(a.calls, want) {
		t.Fatalf("applier calls %q, want %q", a.calls, want)
	}
}

func isPermanent(err error) bool {
	permanent := reflect.TypeOf(consume.Permanent(errors.New("any")))
	for ; err != nil; err = errors.Unwrap(err) {
		if reflect.TypeOf(err) == permanent {
			return true
		}
	}
	return false
}

func TestAnApplierFailureReachesTheConsumeLoopWithItsRetryClass(t *testing.T) {
	refused := errors.New("connection refused")
	events := map[string]struct {
		record rec
		call   string
	}{
		"cancel of a pending order": {cancelledRecord(t, "o1", stPending, 1000), "undo cancel:o1"},
		"cancel of a paid order":    {cancelledRecord(t, "o1", stPaid, 1000), "undo cancel:o1"},
		"return":                    {returnRecord(t, "o1", "r1", 400), "undo return:r1"},
		"undo":                      {partialReturn().record(t), "undo return:r1"},
		"paid with a breakdown": {
			paidBreakdownRecord(t, "o1", 1000, breakdown{items: amt(1000), shipping: amt(0), shop: amt(0), platform: amt(0)}, "s1"),
			"breakdown o1 s1 1000 items=1000 shipping=0 shop=0 platform=0",
		},
	}
	failures := map[string]struct {
		err       error
		permanent bool
	}{
		"no failure":     {},
		"store failure":  {err: fmt.Errorf("begin: %w", refused)},
		"not settled":    {err: fmt.Errorf("load: %w", payment.ErrNotSettled), permanent: true},
		"invalid amount": {err: fmt.Errorf("load: %w", payment.ErrInvalidAmount), permanent: true},
		"undo differs":   {err: fmt.Errorf("apply: %w", store.ErrUndoDiffers), permanent: true},
		"batch conflict": {err: fmt.Errorf("apply: %w", books.ErrBatchConflict), permanent: true},
	}
	for eventName, event := range events {
		for failureName, failure := range failures {
			t.Run(eventName+" "+failureName, func(t *testing.T) {
				a := &scriptedApplier{err: failure.err}
				err := settlement.NewHandler(a, quiet).Handle(context.Background(), toRecord(event.record))
				wantCalls(t, a, event.call)
				if (err != nil) != (failure.err != nil) {
					t.Fatalf("handler answered %v for the applier error %v", err, failure.err)
				}
				if isPermanent(err) != failure.permanent {
					t.Fatalf("permanent = %v for %v, want %v", isPermanent(err), err, failure.permanent)
				}
				if errors.Is(failure.err, refused) && !errors.Is(err, refused) {
					t.Fatalf("%v lost its cause", err)
				}
			})
		}
	}
}
