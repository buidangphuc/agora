package payment_test

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func (r *attemptRig) answers(undoID string) []*paymentv1.UndoMoneyChanged {
	r.t.Helper()
	rows, err := r.pool.Query(context.Background(), `SELECT payload FROM payment_outbox_events
		WHERE event_type = 'platform.payment.v1.UndoMoneyChanged' ORDER BY seq`)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []*paymentv1.UndoMoneyChanged
	for rows.Next() {
		var payload []byte
		var env eventsv1.EventEnvelope
		m := &paymentv1.UndoMoneyChanged{}
		if err := rows.Scan(&payload); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(payload, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), m); err != nil {
			r.t.Fatal(err)
		}
		if m.GetUndoId() == undoID {
			out = append(out, m)
		}
	}
	return out
}

func (r *attemptRig) wantAnswers(undoID string, want ...paymentv1.UndoTransferState) {
	r.t.Helper()
	var states []paymentv1.UndoTransferState
	for i, a := range r.answers(undoID) {
		if a.GetVersion() != int32(i+1) {
			r.t.Fatalf("answer %d of %s has version %d", i+1, undoID, a.GetVersion())
		}
		states = append(states, a.GetTransferState())
	}
	if !slices.Equal(states, want) {
		r.t.Fatalf("answers of %s: %v, want %v", undoID, states, want)
	}
}

func unpaidCancel(orderID string, money, xu int64) store.UndoAsked {
	value := money + xu
	return store.UndoAsked{Undo: store.Undo{Undo: books.Undo{
		ID: "cancel:" + orderID, OrderID: orderID, SellerID: "seller-" + orderID, Kind: orderv1.UndoKind_UNDO_KIND_CANCEL,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_NONE, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, OrderValue: value,
		Goods: value, Money: money, Xu: xu, GoodsPaid: value, GoodsUndone: value, AllGoodsUndone: true,
	}, Asked: value}}
}

func bookUnpaidCancel(t *testing.T, r *attemptRig, orderID string, money, xu int64) {
	t.Helper()
	if _, err := storetest.PostgresLedger(r.pool).BookUndo(context.Background(), unpaidCancel(orderID, money, xu)); err != nil {
		t.Error(err)
	}
}
