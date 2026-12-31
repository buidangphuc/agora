package reconcile_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type noOrderReads struct{}

func (noOrderReads) GetOrder(context.Context, *orderv1.GetOrderRequest, ...grpc.CallOption) (*orderv1.GetOrderResponse, error) {
	return nil, fmt.Errorf("the settlement handler does not read orders")
}

func TestAGoodwillRefundOfACashOrderTakesThePlatformShareBackOnce(t *testing.T) {
	golden := &orderv1.UndoDecided{}
	testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/undo_decided_goodwill_cash.golden.json", &eventsv1.EventEnvelope{}, golden)
	withXu := proto.CloneOf(golden)
	withXu.Xu, withXu.Money = 1500, golden.GetValue()-1500

	for name, c := range map[string]struct {
		undo *orderv1.UndoDecided
		xu   int64
	}{
		"platform voucher":        {golden, 0},
		"xu and platform voucher": {withXu, 5000},
	} {
		t.Run(name, func(t *testing.T) {
			const platform = int64(10000)
			ev := c.undo
			r := newMoneyRig(t)
			ledger := store.NewPostgresLedgerRepository(r.pool)
			ob, err := outbox.NewStore(r.pool, store.OutboxTable)
			if err != nil {
				t.Fatal(err)
			}
			svc, err := payment.NewService(r.pay, r.wallets, noOrderReads{}, slog.New(slog.DiscardHandler),
				store.NewPgTxWriter(r.pool, ob), store.NewPgAttemptStore(r.pool, ob), ledger, r.settle)
			if err != nil {
				t.Fatal(err)
			}
			h := settlement.NewHandler(svc, slog.New(slog.DiscardHandler))
			handle := func(typ, id string, m proto.Message) {
				t.Helper()
				payload, err := proto.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: id, Type: typ, Payload: payload})
				if err != nil {
					t.Fatal(err)
				}
				if err := h.Handle(t.Context(), consume.Record{Topic: settlement.DefaultTopic, Key: []byte(ev.GetOrderId()), Value: value}); err != nil {
					t.Fatalf("%s: %v", typ, err)
				}
			}
			share := func() (entries, sum int64) {
				t.Helper()
				if err := r.pool.QueryRow(t.Context(), `SELECT count(*), COALESCE(SUM(amount), 0)::BIGINT FROM wallet_ledger
					WHERE type = 'COD_SHARE_REVERSAL' AND seller_id = $1`, ev.GetSellerId()).Scan(&entries, &sum); err != nil {
					t.Fatal(err)
				}
				return entries, sum
			}

			handle(settlement.OrderCompletedEventType, "completed", &orderv1.OrderCompleted{
				OrderId: ev.GetOrderId(), BuyerId: ev.GetBuyerId(), SellerId: ev.GetSellerId(), TotalAmount: ev.GetOrderValue() - c.xu,
				XuAmount: c.xu, PlatformDiscountAmount: platform, Currency: "VND", CompletedAt: timestamppb.Now(),
			})
			o := r.cashOrder(ev.GetOrderId(), orderCompleted, ev.GetOrderValue()-c.xu, c.xu, platform, &orderv1.ValuedReturn{
				ReturnId: ev.GetReturnId(), XuAmount: ev.GetXu(), PlatformDiscountAmount: ev.GetPlatformVoucher(),
			})
			o.SellerId = ev.GetSellerId()
			r.want(subject(reconcile.RuleCodShare, ev.GetOrderId()+"/"+ev.GetReturnId()))

			handle(settlement.UndoDecidedEventType, "undo-decided:"+ev.GetUndoId(), ev)
			handle(settlement.UndoDecidedEventType, "undo-decided:"+ev.GetUndoId(), ev)

			want := -(ev.GetXu() + ev.GetPlatformVoucher())
			if entries, sum := share(); want == 0 || entries != 1 || sum != want {
				t.Fatalf("%d reversals of %d, want one of %d", entries, sum, want)
			}
			r.want()
		})
	}
}
