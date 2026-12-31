package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func refundRequest(mode store.RefundMode, requested int64) store.RefundRequest {
	return store.RefundRequest{
		PaymentID: "p1", Key: "rpc:R1", Source: store.RefundSourceSellerOrAdmin, SourceID: "R1",
		Requested: requested, Mode: mode,
	}
}

func TestARefundRequestNeedsItsIdentityAKnownModeAndAPositiveAmount(t *testing.T) {
	without := func(drop func(*store.RefundRequest)) store.RefundRequest {
		r := refundRequest(store.RefundStrict, 1)
		drop(&r)
		return r
	}
	valid := map[string]store.RefundRequest{
		"strict":                      refundRequest(store.RefundStrict, 1),
		"clamp":                       refundRequest(store.RefundClamp, 1),
		"remainder without an amount": refundRequest(store.RefundRemainder, 0),
	}
	for name, req := range valid {
		if err := store.ValidateRefundRequest(req); err != nil {
			t.Errorf("%s: refused with %v", name, err)
		}
	}
	incomplete := map[string]store.RefundRequest{
		"no payment id": without(func(r *store.RefundRequest) { r.PaymentID = "" }),
		"no key":        without(func(r *store.RefundRequest) { r.Key = "" }),
		"no source":     without(func(r *store.RefundRequest) { r.Source = "" }),
		"no source id":  without(func(r *store.RefundRequest) { r.SourceID = "" }),
		"unset mode":    refundRequest(0, 1),
		"unknown mode":  refundRequest(99, 1),
	}
	for name, req := range incomplete {
		if err := store.ValidateRefundRequest(req); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	above := refundRequest(store.RefundClamp, 100)
	above.Value, above.Undo = 101, &store.UndoSums{}
	if err := store.ValidateRefundRequest(above); !errors.Is(err, store.ErrInvalidAmount) {
		t.Errorf("an undo value above the requested amount: %v, want ErrInvalidAmount", err)
	}
	for _, mode := range []store.RefundMode{store.RefundStrict, store.RefundClamp} {
		for _, amount := range []int64{0, -1} {
			if err := store.ValidateRefundRequest(refundRequest(mode, amount)); !errors.Is(err, store.ErrInvalidAmount) {
				t.Errorf("mode %d amount %d: %v, want ErrInvalidAmount", mode, amount, err)
			}
		}
	}
}

func TestARefundWithoutAModeMovesNoMoney(t *testing.T) {
	s := inMemoryStores(t)
	tx := paidTx(t, s, "o1", 500)
	req := refundRequest(0, 0)
	req.PaymentID = tx.ID
	if _, err := s.settle.ApplyRefund(context.Background(), req); err == nil {
		t.Error("a refund without a mode was accepted")
	}
	wantRefunds(t, s, tx.ID, 0, store.PaymentStatusPaid, 0)
}

func TestPlanDecidesWhatEachModeWritesForEachPaymentStatus(t *testing.T) {
	const (
		pending   = store.PaymentStatusPending
		paid      = store.PaymentStatusPaid
		failed    = store.PaymentStatusFailed
		refunded  = store.PaymentStatusRefunded
		partly    = store.PaymentStatusPartiallyRefunded
		cancelled = store.PaymentStatusCancelled
	)
	type plan struct {
		requested, applied int64
		write              bool
		err                error
	}
	refused := func(err error) plan { return plan{err: err} }
	cases := []struct {
		name     string
		mode     store.RefundMode
		status   store.PaymentStatus
		refunded int64
		request  int64
		want     plan
	}{
		{"strict up to the remainder", store.RefundStrict, paid, 200, 300, plan{300, 300, true, nil}},
		{"strict above the remainder", store.RefundStrict, paid, 200, 301, refused(store.ErrExceedsRemainder)},
		{"strict partly refunded", store.RefundStrict, partly, 200, 300, plan{300, 300, true, nil}},
		{"strict pending", store.RefundStrict, pending, 0, 1, refused(store.ErrNotRefundable)},
		{"strict failed", store.RefundStrict, failed, 0, 1, refused(store.ErrNotRefundable)},
		{"strict refunded", store.RefundStrict, refunded, 500, 1, refused(store.ErrNotRefundable)},
		{"strict cancelled", store.RefundStrict, cancelled, 0, 1, refused(store.ErrNotRefundable)},
		{"clamp below the remainder", store.RefundClamp, paid, 0, 300, plan{300, 300, true, nil}},
		{"clamp above the remainder", store.RefundClamp, partly, 400, 300, plan{300, 100, true, nil}},
		{"clamp refunded records zero", store.RefundClamp, refunded, 500, 300, plan{300, 0, true, nil}},
		{"clamp over-refunded is never negative", store.RefundClamp, paid, 600, 10, plan{10, 0, true, nil}},
		{"clamp pending", store.RefundClamp, pending, 0, 1, refused(store.ErrNotRefundable)},
		{"clamp failed", store.RefundClamp, failed, 0, 1, refused(store.ErrNotRefundable)},
		{"clamp cancelled", store.RefundClamp, cancelled, 0, 1, refused(store.ErrNotRefundable)},
		{"remainder ignores the request", store.RefundRemainder, partly, 200, 7, plan{300, 300, true, nil}},
		{"remainder of nothing", store.RefundRemainder, paid, 500, 0, plan{}},
		{"remainder refunded", store.RefundRemainder, refunded, 500, 0, plan{}},
		{"remainder pending", store.RefundRemainder, pending, 0, 0, plan{}},
		{"remainder failed", store.RefundRemainder, failed, 0, 0, plan{}},
		{"remainder cancelled", store.RefundRemainder, cancelled, 0, 0, plan{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got plan
			got.requested, got.applied, got.write, got.err = store.Plan(
				store.PaymentTransaction{Amount: 500, RefundedAmount: tc.refunded, Status: tc.status}, refundRequest(tc.mode, tc.request))
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAStoredRefundIsAReplayOnlyForTheSamePaymentAndRequestedAmount(t *testing.T) {
	stored := store.Refund{PaymentID: "p1", RequestedAmount: 300, Amount: 100}
	cases := []struct {
		name    string
		payment string
		mode    store.RefundMode
		request int64
		want    error
	}{
		{"strict same amount", "p1", store.RefundStrict, 300, nil},
		{"clamp same amount", "p1", store.RefundClamp, 300, nil},
		{"strict with the applied amount", "p1", store.RefundStrict, 100, store.ErrRefundIDConflict},
		{"clamp with the applied amount", "p1", store.RefundClamp, 100, store.ErrRefundIDConflict},
		{"remainder with another amount", "p1", store.RefundRemainder, 0, nil},
		{"strict on another payment", "p2", store.RefundStrict, 300, store.ErrRefundIDConflict},
		{"remainder on another payment", "p2", store.RefundRemainder, 0, store.ErrRefundIDConflict},
	}
	for _, tc := range cases {
		req := refundRequest(tc.mode, tc.request)
		req.PaymentID = tc.payment
		if err := store.ReplayOf(stored, req); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestAPaymentIsRefundedOnlyOnceItsWholeAmountIs(t *testing.T) {
	if got := store.RefundedStatus(500, 499); got != store.PaymentStatusPartiallyRefunded {
		t.Errorf("499 of 500: status %d, want partially refunded", got)
	}
	if got := store.RefundedStatus(500, 500); got != store.PaymentStatusRefunded {
		t.Errorf("500 of 500: status %d, want refunded", got)
	}
}
