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
