package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type goodwillRig struct {
	h       *rpc.OrderHandler
	audit   *fakeAudit
	outbox  *pgOutbox
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
	broken  *atomic.Bool
	log     *bytes.Buffer
}

func newGoodwillRig(t *testing.T) *goodwillRig {
	t.Helper()
	r := &goodwillRig{audit: &fakeAudit{}, outbox: newPGOutbox(t.Context(), t), broken: &atomic.Bool{}, log: &bytes.Buffer{}}
	r.orders = r.outbox.orders()
	r.returns = r.outbox.returns(store.WithReturnUndoOutbox(func(d store.DecidedUndo) (outbox.Row, []byte, error) {
		if r.broken.Load() {
			return outbox.Row{}, nil, errors.New("boom")
		}
		return events.BuildUndoDecidedOutboxRow(d)
	}))
	logger := slog.New(slog.NewTextHandler(r.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc := newSvc(t, r.orders, nil, r.returns, nil, nil, logger)
	r.h = newHandler(t, svc, nil, logger, withAudit(r.audit))
	return r
}

func (r *goodwillRig) order(t *testing.T, st store.OrderStatus, paid bool) store.Order {
	t.Helper()
	o, err := r.orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 300000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 300000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.outbox.pool.Exec(t.Context(), `UPDATE orders SET status = $2, paid_at = CASE WHEN $3 THEN now() END, delivered_at = CASE WHEN $2 = 4 THEN now() END WHERE id = $1`,
		o.ID, int32(st), paid); err != nil {
		t.Fatal(err)
	}
	return o
}

func (r *goodwillRig) shipped(t *testing.T) store.Order {
	t.Helper()
	return r.order(t, store.OrderStatusShipped, true)
}

func (r *goodwillRig) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := r.outbox.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (r *goodwillRig) undos(t *testing.T) int {
	t.Helper()
	return r.count(t, `SELECT count(*) FROM order_undos`)
}

func goodwillReq(orderID, refundID string, goods int64) *orderv1.CreateGoodwillRefundRequest {
	return &orderv1.CreateGoodwillRefundRequest{ReasonCode: orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY, OrderId: orderID, RefundId: refundID, GoodsAmount: goods, Note: "late"}
}

func staffRefunder(id string) context.Context { return scopedUser(id, staffperm.PaymentRefund) }

func wantReason(t *testing.T, err error, code codes.Code, reason string) map[string]string {
	t.Helper()
	wantCode(t, err, code)
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == reason {
			return info.GetMetadata()
		}
	}
	t.Fatalf("err = %v, want the reason %s", err, reason)
	return nil
}

func TestASellerGivesMoneyBack(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	res, err := r.h.CreateGoodwillRefund(scopedUser("seller_1"), goodwillReq(o.ID, "a", 200000))
	if err != nil {
		t.Fatal(err)
	}
	if res.GetUndoId() != "rpc:a" || res.GetMoney() != 200000 || res.GetXu() != 0 ||
		res.GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || res.GetReturnId() != "" {
		t.Fatalf("response = %v", res)
	}
}

func TestACashRefundNamesItsClaim(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.order(t, store.OrderStatusCompleted, false)
	res, err := r.h.CreateGoodwillRefund(scopedUser("seller_1"), goodwillReq(o.ID, "a", 100))
	if err != nil {
		t.Fatal(err)
	}
	if res.GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH || res.GetReturnId() == "" {
		t.Fatalf("response = %v", res)
	}
	got, err := r.h.GetReturnRequest(scopedUser("buyer_1"), &orderv1.GetReturnRequestRequest{Id: res.GetReturnId()})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetReturnRequest().GetKind() != orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY {
		t.Fatalf("return = %v", got)
	}
}

func TestNobodyElseGivesMoneyBack(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	for name, c := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"visitor":        {context.Background(), codes.Unauthenticated},
		"buyer":          {scopedUser("buyer_1"), codes.PermissionDenied},
		"another seller": {scopedUser("seller_2"), codes.PermissionDenied},
		"other rights":   {scopedUser("member_1", staffperm.PaymentView, staffperm.OrderEdit), codes.PermissionDenied},
		"service":        {serviceWith(staffperm.All()...), codes.PermissionDenied},
	} {
		_, err := r.h.CreateGoodwillRefund(c.ctx, goodwillReq(o.ID, "a", 100))
		if status.Code(err) != c.want {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if r.undos(t) != 0 || r.audit.n() != 0 {
		t.Fatalf("%d undos, %d audit events", r.undos(t), r.audit.n())
	}
}

func wrongGoodwillRequests(orderID string) map[string]*orderv1.CreateGoodwillRefundRequest {
	req := func(change func(*orderv1.CreateGoodwillRefundRequest)) *orderv1.CreateGoodwillRefundRequest {
		r := goodwillReq(orderID, "a", 100)
		change(r)
		return r
	}
	return map[string]*orderv1.CreateGoodwillRefundRequest{
		"no order":       req(func(r *orderv1.CreateGoodwillRefundRequest) { r.OrderId = "" }),
		"no refund id":   req(func(r *orderv1.CreateGoodwillRefundRequest) { r.RefundId = "" }),
		"long refund id": req(func(r *orderv1.CreateGoodwillRefundRequest) { r.RefundId = strings.Repeat("a", 65) }),
		"space":          req(func(r *orderv1.CreateGoodwillRefundRequest) { r.RefundId = "a b" }),
		"negative goods": req(func(r *orderv1.CreateGoodwillRefundRequest) { r.GoodsAmount, r.ShippingAmount = -1, 2 }),
		"negative fee":   req(func(r *orderv1.CreateGoodwillRefundRequest) { r.ShippingAmount = -1 }),
		"sum of zero":    req(func(r *orderv1.CreateGoodwillRefundRequest) { r.GoodsAmount = 0 }),
		"no reason":      req(func(r *orderv1.CreateGoodwillRefundRequest) { r.ReasonCode = 0 }),
		"long note":      req(func(r *orderv1.CreateGoodwillRefundRequest) { r.Note = strings.Repeat("ă", 501) }),
		"unknown bearer": req(func(r *orderv1.CreateGoodwillRefundRequest) { r.BorneBy = 99 }),
	}
}

func TestAWrongGoodwillRequestIsRefused(t *testing.T) {
	r := newGoodwillRig(t)
	o := r.shipped(t)
	for name, req := range wrongGoodwillRequests(o.ID) {
		if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
	if r.undos(t) != 0 || r.audit.n() != 0 {
		t.Fatalf("%d undos, %d audit events", r.undos(t), r.audit.n())
	}
}

func TestStaffChooseWhoBearsAGoodwillRefund(t *testing.T) {
	r := newGoodwillRig(t)
	seller := scopedUser("seller_1")
	for _, paid := range []bool{true, false} {
		status := store.OrderStatusShipped
		if !paid {
			status = store.OrderStatusCompleted
		}
		for i, tc := range []struct{ asked, want orderv1.UndoBearer }{
			{orderv1.UndoBearer_UNDO_BEARER_AGORA, orderv1.UndoBearer_UNDO_BEARER_AGORA},
			{orderv1.UndoBearer_UNDO_BEARER_SELLER, orderv1.UndoBearer_UNDO_BEARER_SELLER},
			{orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED, orderv1.UndoBearer_UNDO_BEARER_SELLER},
		} {
			o := r.order(t, status, paid)
			id := fmt.Sprintf("%t-%d", paid, i)
			req := goodwillReq(o.ID, id, 100)
			req.BorneBy = tc.asked
			before := r.audit.n()
			if tc.asked == orderv1.UndoBearer_UNDO_BEARER_AGORA {
				_, err := r.h.CreateGoodwillRefund(seller, req)
				wantCode(t, err, codes.PermissionDenied)
				if r.audit.n() != before || r.count(t, `SELECT count(*) FROM order_undos WHERE order_id = $1`, o.ID) != 0 {
					t.Fatalf("%s: the refusal of the seller wrote something", id)
				}
			}
			if _, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req); err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			if got := r.audit.calls[before].Meta["borne_by"]; got != tc.want.String() {
				t.Fatalf("%s: audit borne_by = %s", id, got)
			}
			var bearer string
			var goods int64
			var body []byte
			if err := r.outbox.pool.QueryRow(t.Context(), `SELECT borne_by, goods_value, decided_event FROM order_undos WHERE order_id = $1`, o.ID).
				Scan(&bearer, &goods, &body); err != nil {
				t.Fatal(err)
			}
			var ev orderv1.UndoDecided
			if err := proto.Unmarshal(body, &ev); err != nil {
				t.Fatal(err)
			}
			if bearer != enumtext.Of(tc.want) || ev.GetBorneBy() != tc.want || goods != 100 || ev.GetMoney() != 100 {
				t.Fatalf("%s: bearer %s, event %v, goods %d, money %d", id, bearer, ev.GetBorneBy(), goods, ev.GetMoney())
			}
		}
	}
}

func TestTheRefusalsOfAGoodwillRefundHaveReasons(t *testing.T) {
	r := newGoodwillRig(t)
	seller := scopedUser("seller_1")
	paid := r.order(t, store.OrderStatusPaid, true)
	_, err := r.h.CreateGoodwillRefund(seller, goodwillReq(paid.ID, "a", 300000))
	wantReason(t, err, codes.FailedPrecondition, "CANCEL_ORDER_INSTEAD")
	_, err = r.h.CreateGoodwillRefund(seller, goodwillReq(paid.ID, "a", 300001))
	meta := wantReason(t, err, codes.FailedPrecondition, "REFUND_ABOVE_REST")
	if meta["goods_left"] != "300000" || meta["shipping_left"] != "0" {
		t.Fatalf("metadata = %v", meta)
	}
	unpaid := r.order(t, store.OrderStatusPending, false)
	_, err = r.h.CreateGoodwillRefund(seller, goodwillReq(unpaid.ID, "a", 100))
	wantReason(t, err, codes.FailedPrecondition, "ORDER_NOT_REFUNDABLE")
	if _, err := r.h.CreateGoodwillRefund(seller, goodwillReq(paid.ID, "b", 100)); err != nil {
		t.Fatal(err)
	}
	_, err = r.h.CreateGoodwillRefund(seller, goodwillReq(paid.ID, "b", 200))
	wantReason(t, err, codes.AlreadyExists, "REFUND_ID_TAKEN")
}

func TestTheNoteOfAGoodwillRefundStaysWithTheUndo(t *testing.T) {
	const note = "buyer complaint 123"
	r := newGoodwillRig(t)
	o := r.shipped(t)
	req := goodwillReq(o.ID, "a", 100)
	req.Note = "  " + note + "  "
	res, err := r.h.CreateGoodwillRefund(staffRefunder("adm-1"), req)
	if err != nil {
		t.Fatal(err)
	}
	if n := r.count(t, `SELECT count(*) FROM order_undos WHERE note = $1`, note); n != 1 {
		t.Fatalf("%d rows hold the note", n)
	}
	for _, v := range r.audit.calls[0].Meta {
		if strings.Contains(v, note) {
			t.Fatalf("audit holds the note: %v", r.audit.calls[0].Meta)
		}
	}
	if strings.Contains(res.String(), note) || strings.Contains(r.log.String(), note) {
		t.Fatalf("answer %v or log %s holds the note", res, r.log)
	}
	if n := r.count(t, `SELECT count(*) FROM order_outbox_events WHERE position(convert_to($1, 'UTF8') in payload) > 0`, note); n != 0 {
		t.Fatalf("%d events hold the note", n)
	}
}
