package rpc_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func refundAudit(actor, orderID, refundID string, goods int64) auditCall {
	return auditCall{actor, "order.goodwill_refund", "order", orderID, map[string]string{
		"refund_id": refundID, "goods_amount": strconv.FormatInt(goods, 10), "shipping_amount": "0", "borne_by": "UNDO_BEARER_SELLER", "reason": "late_delivery",
	}}
}

func TestAStaffRefundWritesOneAuditEvent(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq(o.ID, "rf-1", 200000)); err != nil {
		t.Fatal(err)
	}
	wantAudit(t, r.audit, refundAudit("adm-1", o.ID, "rf-1", 200000))
	if n := r.count(t, `SELECT undone_goods::int FROM orders WHERE id = $1`, o.ID); n != 200000 {
		t.Fatalf("%d undone", n)
	}
}

func TestAStaffRefundIsAuditedFirst(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	seen := -1
	r.audit.during = func() { seen = r.undos(t) }
	if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq(o.ID, "a", 100)); err != nil {
		t.Fatal(err)
	}
	if seen != 0 || r.undos(t) != 1 {
		t.Fatalf("%d undos at the audit write, %d after", seen, r.undos(t))
	}
}

func TestAMemberWhoSellsIsAudited(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	if _, err := r.h.CreateGoodwillRefund(scopedUser("seller_1", staffperm.PaymentRefund), goodwillReq(o.ID, "a", 100)); err != nil {
		t.Fatal(err)
	}
	wantAudit(t, r.audit, refundAudit("seller_1", o.ID, "a", 100))
}

func TestTheAuditOfARefundHoldsNoNote(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	id := strings.Repeat("r", 64)
	req := goodwillReq(o.ID, id, 100)
	req.Note = "buyer complaint 123"
	if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req); err != nil {
		t.Fatal(err)
	}
	wantAudit(t, r.audit, refundAudit("adm-1", o.ID, id, 100))
}

func TestARefusedRequestIsNotAudited(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	wrong := wrongGoodwillRequests(o.ID)
	for _, name := range []string{"no order", "space", "sum of zero", "empty note"} {
		_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), wrong[name])
		wantCode(t, err, codes.InvalidArgument)
	}
	_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq("missing", "a", 100))
	wantCode(t, err, codes.NotFound)
	_, err = r.h.CreateGoodwillRefund(context.Background(), goodwillReq(o.ID, "a", 100))
	wantCode(t, err, codes.Unauthenticated)
	if r.audit.n() != 0 {
		t.Fatalf("audit calls = %+v", r.audit.calls)
	}
}

func TestAStaffRefundFailsClosed(t *testing.T) {
	r := newGoodwillRig(t)
	r.audit.err = errAuditDown
	for name, o := range map[string]store.Order{"online": r.shipped(t), "cash": r.order(t, store.OrderStatusCompleted, false)} {
		_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq(o.ID, name, 100))
		wantCode(t, err, codes.Unavailable)
		if !strings.Contains(err.Error(), "audit trail unavailable") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if r.undos(t) != 0 || r.count(t, `SELECT count(*) FROM order_outbox_events`) != 0 || r.count(t, `SELECT count(*) FROM order_returns`) != 0 {
		t.Fatal("something was written")
	}
}

func TestASlowAuditRefusesTheRefund(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	r.audit.block = true
	start := time.Now()
	_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq(o.ID, "a", 100))
	wantCode(t, err, codes.Unavailable)
	if took := time.Since(start); took > 3*time.Second || r.undos(t) != 0 {
		t.Fatalf("took %v with %d undos", took, r.undos(t))
	}
}

func TestARetryAfterAFailureRefundsOnce(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	req := goodwillReq(o.ID, "R-1", 200000)
	r.broken.Store(true)
	_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req)
	wantCode(t, err, codes.Internal)
	r.broken.Store(false)
	if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req); err != nil {
		t.Fatal(err)
	}
	if r.undos(t) != 1 || r.audit.n() != 2 || r.audit.calls[0].Meta["refund_id"] != "R-1" || r.audit.calls[1].Meta["refund_id"] != "R-1" {
		t.Fatalf("%d undos, audit %+v", r.undos(t), r.audit.calls)
	}
}

func TestAReplayOfAStaffRefundRefundsOnce(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	var ids []string
	for range 2 {
		res, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), goodwillReq(o.ID, "a", 200000))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, res.GetUndoId())
	}
	if ids[0] != ids[1] || r.undos(t) != 1 || r.count(t, `SELECT count(*) FROM order_outbox_events WHERE event_type = 'platform.order.v1.UndoDecided'`) != 1 {
		t.Fatalf("ids %v, %d undos", ids, r.undos(t))
	}
}

func TestAStaffRefundAboveTheRestIsRefused(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	_, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), &orderv1.CreateGoodwillRefundRequest{ReasonCode: orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY, OrderId: o.ID, RefundId: "a", GoodsAmount: 300001, Note: "n"})
	wantReason(t, err, codes.FailedPrecondition, "REFUND_ABOVE_REST")
	if r.undos(t) != 0 {
		t.Fatalf("%d undos", r.undos(t))
	}
}

func TestASellerRefundNeedsNoAudit(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	for i, down := range []error{nil, errAuditDown} {
		r.audit.err = down
		if _, err := r.h.CreateGoodwillRefund(scopedUser("seller_1"), goodwillReq(o.ID, strconv.Itoa(i), 100)); err != nil {
			t.Fatal(err)
		}
	}
	if r.audit.n() != 0 {
		t.Fatalf("audit calls = %+v", r.audit.calls)
	}
}
