package rpc_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestAGoodwillRefundNeedsAReason(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	staff := scopedUser("adm-1", staffperm.PaymentRefund, staffperm.RefundView)
	ask := func(id string, reason orderv1.GoodwillReason, note string) *orderv1.CreateGoodwillRefundRequest {
		return &orderv1.CreateGoodwillRefundRequest{OrderId: o.ID, RefundId: id, GoodsAmount: 1000, ReasonCode: reason, Note: note}
	}
	for name, req := range map[string]*orderv1.CreateGoodwillRefundRequest{
		"no reason":          ask("a", orderv1.GoodwillReason_GOODWILL_REASON_UNSPECIFIED, "late"),
		"unknown reason":     ask("b", orderv1.GoodwillReason(99), "late"),
		"other without note": ask("c", orderv1.GoodwillReason_GOODWILL_REASON_OTHER, "  "),
		"note of 501":        ask("d", orderv1.GoodwillReason_GOODWILL_REASON_OTHER, strings.Repeat("n", 501)),
	} {
		_, err := r.h.CreateGoodwillRefund(staff, req)
		t.Run(name, func(t *testing.T) { wantCode(t, err, codes.InvalidArgument) })
	}
	if n := r.undos(t); n != 0 {
		t.Fatalf("refunds after the refusals = %d, want 0", n)
	}
	if _, err := r.h.CreateGoodwillRefund(staff, ask("e", orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.h.CreateGoodwillRefund(staff, ask("f", orderv1.GoodwillReason_GOODWILL_REASON_OTHER, strings.Repeat("n", 500))); err != nil {
		t.Fatal(err)
	}
	res, err := r.h.ListOrderUndos(staff, &orderv1.ListOrderUndosRequest{OrderId: o.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]orderv1.GoodwillReason{}
	for _, u := range res.GetUndos() {
		got[u.GetUndoId()] = u.GetGoodwillReason()
	}
	if got["rpc:e"] != orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY || got["rpc:f"] != orderv1.GoodwillReason_GOODWILL_REASON_OTHER {
		t.Fatalf("goodwill reasons = %v", got)
	}
}
