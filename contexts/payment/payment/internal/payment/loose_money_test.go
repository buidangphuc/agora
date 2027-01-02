package payment_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type told struct {
	version int32
	state   paymentv1.UndoTransferState
	reason  store.UnmatchedReason
	amount  int64
	order   string
}

func (r *attemptRig) looseEvents() []store.UnmatchedChange {
	r.t.Helper()
	if r.pool == nil {
		_, _, loose := r.ledger.Changes()
		return loose
	}
	rows, err := r.pool.Query(context.Background(), `SELECT event_id, payload FROM payment_outbox_events
		WHERE event_type = 'platform.payment.v1.UnmatchedMoneyChanged' ORDER BY seq`)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []store.UnmatchedChange
	for rows.Next() {
		var eventID string
		var payload []byte
		var env eventsv1.EventEnvelope
		m := &paymentv1.UnmatchedMoneyChanged{}
		if err := rows.Scan(&eventID, &payload); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(payload, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), m); err != nil {
			r.t.Fatal(err)
		}
		if want := fmt.Sprintf("unmatched-money:%s:%d", m.GetId(), m.GetVersion()); eventID != want {
			r.t.Fatalf("event id %s, want %s", eventID, want)
		}
		out = append(out, store.UnmatchedChange{
			ID: m.GetId(), BuyerID: m.GetBuyerId(), OrderID: m.GetOrderId(), Amount: m.GetAmount(), Reason: m.GetReason(),
			State: m.GetState(), Method: m.GetPaymentMethod(), Version: m.GetVersion(), At: m.GetChangedAt().AsTime(),
		})
	}
	return out
}

func (r *attemptRig) wantTold(want ...told) {
	r.t.Helper()
	var got []told
	for _, c := range r.looseEvents() {
		if c.BuyerID != "buyer-1" || c.Method != paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO || c.At.IsZero() {
			r.t.Fatalf("event %+v, want the buyer, the method and the time", c)
		}
		got = append(got, told{c.Version, c.State, c.Reason, c.Amount, c.OrderID})
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("told %+v, want %+v", got, want)
	}
}

func (r *attemptRig) scripted(sent, asked *payment.RefundState) {
	r.svc = newSvc(r.payments, nil, r.orders, nil, withAttempts(r.attempts), withSettlement(r.settlement),
		withOptions(payment.WithProvider(scriptedProvider{fixtureProvider(), sent, asked}), payment.WithClock(r.clock.Now)))
}

func (r *attemptRig) sweepRefunds(n int) {
	r.t.Helper()
	for range n {
		r.clock.add(6 * time.Hour)
		if err := r.svc.SweepRefunds(context.Background()); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *attemptRig) onlyRefund() store.ProviderRefund {
	r.t.Helper()
	all := r.allRefunds()
	if len(all) != 1 {
		r.t.Fatalf("refunds %+v, want one", all)
	}
	return all[0]
}

func TestAWrongAmountIsToldUntilItIsBack(t *testing.T) {
	eachAttemptBackend(t, func(_ *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		query := r.complete(a.ID, payment.MockWrongAmount)
		for range 10 {
			r.deliver(query)
		}
		first := told{1, onItsWay, store.UnmatchedWrongAmount, 1001, "o1"}
		r.wantTold(first)
		r.sweep()
		r.sweep()
		r.wantTold(first, told{2, paidOut, store.UnmatchedWrongAmount, 1001, "o1"})
	})
}

func TestTheWaysOutOfAStuckReturnAreTold(t *testing.T) {
	ctx := context.Background()
	start := func(_ *testing.T, r *attemptRig, sent, asked *payment.RefundState) (string, func(int32, paymentv1.UndoTransferState) told) {
		r.order("o1", 1000)
		a := r.start("o1")
		r.complete(a.ID, payment.MockWrongAmount)
		r.scripted(sent, asked)
		return r.onlyRefund().ID, func(v int32, s paymentv1.UndoTransferState) told {
			return told{v, s, store.UnmatchedWrongAmount, 1001, "o1"}
		}
	}
	t.Run("refused twice and paid by hand", func(t *testing.T) {
		eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
			sent, asked := payment.RefundRefused, payment.RefundRefused
			id, at := start(t, r, &sent, &asked)
			r.sweepRefunds(9)
			r.wantTold(at(1, onItsWay))
			r.sweepRefunds(1)
			r.wantTold(at(1, onItsWay), at(2, stuck))
			if _, err := r.svc.RetryProviderRefund(ctx, id, "", "fp"); err != nil {
				t.Fatal(err)
			}
			r.sweepRefunds(9)
			r.wantTold(at(1, onItsWay), at(2, stuck), at(3, onItsWay))
			r.sweepRefunds(1)
			if _, err := r.svc.RecordRefundPaidByHand(ctx, id, "bank transfer", "FT123", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); err != nil {
				t.Fatal(err)
			}
			r.wantTold(at(1, onItsWay), at(2, stuck), at(3, onItsWay), at(4, stuck), at(5, byHand))
		})
	})
	t.Run("the provider is paying it", func(t *testing.T) {
		eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
			sent, asked := payment.RefundRefused, payment.RefundRefused
			id, at := start(t, r, &sent, &asked)
			r.sweepRefunds(10)
			asked = payment.RefundPending
			if _, err := r.svc.RecordRefundPaidByHand(ctx, id, "bank transfer", "FT123", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrRefundAlreadyPaid) {
				t.Fatalf("got %v, want ErrRefundAlreadyPaid", err)
			}
			asked = payment.RefundPaid
			r.sweepRefunds(1)
			r.wantTold(at(1, onItsWay), at(2, stuck), at(3, onItsWay), at(4, paidOut))
		})
	})
}

func TestTheOrderOfLooseMoneyIsNamedOnlyWhenItIsKnown(t *testing.T) {
	t.Run("two orders paid twice", func(t *testing.T) {
		eachAttemptBackend(t, func(_ *testing.T, r *attemptRig) {
			r.order("o1", 1000)
			r.order("o2", 700)
			a := r.start("o1", "o2")
			r.complete(a.ID, payment.MockPaid)
			r.complete(a.ID, payment.MockPaid)
			r.wantTold(told{1, onItsWay, store.UnmatchedDuplicatePayment, 1700, ""})
		})
	})
	t.Run("one of two orders does not wait", func(t *testing.T) {
		eachAttemptBackend(t, func(_ *testing.T, r *attemptRig) {
			r.order("o1", 1000)
			r.order("o2", 700)
			a := r.start("o1", "o2")
			r.orders.orders["o2"].Status = orderv1.OrderStatus_ORDER_STATUS_SHIPPED
			r.complete(a.ID, payment.MockPaid)
			r.wantTold(told{1, onItsWay, store.UnmatchedOrderNotPending, 700, "o2"})
		})
	})
}

func (r *attemptRig) twoAttempts(orderID string) (store.Attempt, store.Attempt) {
	r.t.Helper()
	first := r.start(orderID)
	r.clock.add(first.ExpiresAt.Sub(r.clock.Now()) + time.Second)
	second := r.start(orderID)
	if first.ID == second.ID {
		r.t.Fatal("want two attempts")
	}
	return first, second
}

func (r *attemptRig) bookCancel(orderID string) {
	r.t.Helper()
	if _, err := r.settlement.BookUndo(context.Background(), unpaidCancel(orderID, 392000, 0)); err != nil {
		r.t.Error(err)
	}
}

func TestLateMoneyOfACancelIsToldOnce(t *testing.T) {
	for name, cancelAfter := range map[string]int{"both after the cancel was booked": 0, "one before and one after": 1, "both before it was read": 2} {
		t.Run(name, func(t *testing.T) {
			eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
				r.order("o1", 392000)
				a, b := r.twoAttempts("o1")
				r.orders.orders["o1"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
				var first []store.Unmatched
				for i, id := range []string{a.ID, b.ID} {
					if i == cancelAfter {
						r.bookCancel("o1")
					}
					r.complete(id, payment.MockPaid)
					if i == 0 {
						var err error
						if first, err = r.attempts.UnmatchedMoney(context.Background(), id); err != nil || len(first) != 1 {
							t.Fatalf("%+v, %v, want the first money", first, err)
						}
					}
				}
				if cancelAfter == 2 {
					r.bookCancel("o1")
				}
				want := told{1, onItsWay, store.UnmatchedOrderCancelled, 392000, "o1"}
				r.wantTold(want)
				r.sweep()
				r.wantTold(want, told{2, paidOut, store.UnmatchedOrderCancelled, 392000, "o1"})
				for _, c := range r.looseEvents() {
					if c.ID == first[0].ID {
						t.Fatalf("the money of the cancel is told: %+v", c)
					}
				}
				tx, err := r.svc.GetPayment(context.Background(), "", "o1")
				if err != nil || len(tx.Refunds) != 1 || tx.Refunds[0].ProviderStatus != store.ProviderRefundSucceeded {
					t.Fatalf("%+v, %v, want the undo to tell the way back of one transfer", tx.Refunds, err)
				}
				if r.pool != nil {
					var named string
					if err := r.pool.QueryRow(context.Background(), `SELECT transfer_id FROM payment_undos WHERE undo_id = 'cancel:o1'`).Scan(&named); err != nil || named != store.UnmatchedRefundID(first[0].ID) {
						t.Fatalf("the undo names %s, %v, want the first money", named, err)
					}
					if got := r.answers("cancel:o1"); got[len(got)-1].GetTransferState() != paidOut {
						t.Fatalf("answers %v, want the money paid", got)
					}
				}
			})
		})
	}
}

func TestTwoReceiptsAndACancelAtOnce(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	for i := range 50 {
		id := fmt.Sprintf("o%d", i)
		r.order(id, 392000)
		a, b := r.twoAttempts(id)
		r.orders.orders[id].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
		var wg sync.WaitGroup
		for _, attempt := range []string{a.ID, b.ID} {
			wg.Go(func() {
				if _, _, err := r.svc.CompleteMockPayment(ctx, attempt, payment.MockPaid); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Go(func() { r.bookCancel(id) })
		wg.Wait()
		r.clock.add(2 * time.Minute)
		if err := r.svc.SweepPayments(ctx); err != nil {
			t.Fatal(err)
		}
		var named string
		if err := r.pool.QueryRow(ctx, `SELECT transfer_id FROM payment_undos WHERE undo_id = $1`, "cancel:"+id).Scan(&named); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		var about []string
		for _, c := range r.looseEvents() {
			if c.OrderID == id {
				about = append(about, store.UnmatchedRefundID(c.ID))
			}
		}
		if len(about) != 1 || about[0] == named {
			t.Fatalf("run %d: events about %v, the undo names %s, want one event about the other transfer", i, about, named)
		}
	}
}

func TestTheAgeOfLooseMoneyFollowsTheCommits(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	r.order("o1", 392000)
	a := r.start("o1")
	r.orders.orders["o1"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED

	holder, err := r.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	var txID string
	if err := holder.QueryRow(ctx, `SELECT id FROM payment_transactions WHERE order_id = 'o1' FOR UPDATE`).Scan(&txID); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := r.svc.CompleteMockPayment(ctx, a.ID, payment.MockPaid); err != nil {
			t.Error(err)
		}
	}()
	for waiting := 0; waiting == 0; time.Sleep(10 * time.Millisecond) {
		if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := holder.Exec(ctx, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', 'earlier', 'other', 392000, now(), now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, `INSERT INTO unmatched_money (id, provider, provider_txn_id, transaction_id, amount, reason, created_at)
		VALUES ('mock:earlier', 'mock', 'earlier', $1, 392000, 'ORDER_CANCELLED', clock_timestamp())`, txID); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
	r.wantTold(told{1, onItsWay, store.UnmatchedOrderCancelled, 392000, "o1"})
}

func TestMoneyOfAnUnknownPaymentTellsNobody(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		if _, err := r.attempts.RecordReceipt(context.Background(), store.Receipt{
			Provider: payment.MockProviderName, ProviderTxnID: "stray", AttemptID: "no-such-attempt", Amount: 5000, ReceivedAt: r.clock.Now(),
		}, r.clock.Now()); err != nil {
			t.Fatal(err)
		}
		sent, asked := payment.RefundRefused, payment.RefundRefused
		r.scripted(&sent, &asked)
		if err := r.svc.SweepPayments(context.Background()); err != nil {
			t.Fatal(err)
		}
		r.sweepRefunds(10)
		if got := r.onlyRefund(); got.Status != store.ProviderRefundFailed || got.UnmatchedReason != store.UnmatchedUnknownAttempt {
			t.Fatalf("%+v, want a failed transfer of unknown money", got)
		}
		r.wantTold()
	})
}

func TestTheRefundOfAnUndoIsNotLoose(t *testing.T) {
	ctx := context.Background()
	r := newStuckRig(t)
	r.tryTimes(10)
	if _, err := r.svc.RetryProviderRefund(ctx, "rpc:R", "", "fp"); err != nil {
		t.Fatal(err)
	}
	r.sent, r.asked = payment.RefundPaid, payment.RefundPaid
	r.tryTimes(1)
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay, paidOut)
	r.wantTold()
}

func TestLooseMoneyAndItsEventAreStoredTogether(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	broken := true
	rows := events.SellerMoneyRows()
	unmatched := rows.Unmatched
	rows.Unmatched = func(c store.UnmatchedChange) (outbox.Row, error) {
		if broken {
			return outbox.Row{}, errors.New("outbox write fails")
		}
		return unmatched(c)
	}
	ob := outboxStore(t, r.pool)
	r.attempts = store.NewPgAttemptStore(r.pool, ob, events.UndoAnswerRow, store.NewSellerMoney(ob, rows))
	r.build(func(opts ...payment.Option) *payment.Service {
		return newSvc(r.payments, nil, r.orders, nil, withWriter(store.NewPgTxWriter(r.pool, ob)), withAttempts(r.attempts),
			withSettlement(storetest.PostgresLedger(r.pool)),
			withOptions(append(opts, payment.WithProvider(mustProvider(mockSet(t), r.mock)))...))
	})
	r.order("o1", 1000)
	a := r.start("o1")
	r.complete(a.ID, payment.MockWrongAmount)
	var money, transfers, open int
	count := `SELECT (SELECT count(*) FROM unmatched_money), (SELECT count(*) FROM provider_refunds),
		(SELECT count(*) FROM provider_receipts WHERE done_at IS NULL)`
	if err := r.pool.QueryRow(ctx, count).Scan(&money, &transfers, &open); err != nil || money != 0 || transfers != 0 || open != 1 {
		t.Fatalf("%d rows, %d transfers, %d open receipts, %v, want only the open receipt", money, transfers, open, err)
	}
	broken = false
	r.clock.add(2 * time.Minute)
	if err := r.svc.SweepPayments(ctx); err != nil {
		t.Fatal(err)
	}
	first := told{1, onItsWay, store.UnmatchedWrongAmount, 1001, "o1"}
	r.wantTold(first)

	broken = true
	_ = r.svc.SweepRefunds(ctx)
	var status string
	var version int
	if err := r.pool.QueryRow(ctx, `SELECT status, version FROM provider_refunds`).Scan(&status, &version); err != nil || status != "SENT" || version != 1 {
		t.Fatalf("transfer %s version %d, %v, want it as before its end", status, version, err)
	}
	r.wantTold(first)
	broken = false
	r.sweepRefunds(1)
	r.sweepRefunds(1)
	r.wantTold(first, told{2, paidOut, store.UnmatchedWrongAmount, 1001, "o1"})
}
