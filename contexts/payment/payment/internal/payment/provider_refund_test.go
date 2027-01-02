package payment_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func (r *attemptRig) pay(orderIDs ...string) store.Attempt {
	r.t.Helper()
	a := r.start(orderIDs...)
	r.complete(a.ID, payment.MockPaid)
	return a
}

func (r *attemptRig) wantRefund(id string, status store.ProviderRefundStatus, amount int64, sends int) store.ProviderRefund {
	r.t.Helper()
	ctx := context.Background()
	got, err := r.attempts.GetProviderRefund(ctx, id)
	if err != nil {
		r.t.Fatalf("refund %s: %v", id, err)
	}
	mock, _, err := r.mock.MockRefund(ctx, id)
	if err != nil {
		r.t.Fatal(err)
	}
	if got.Status != status || got.Amount != amount || mock.Sends != sends {
		r.t.Fatalf("refund %s is %s of %d after %d sends, want %s of %d after %d", id, got.Status, got.Amount, mock.Sends, status, amount, sends)
	}
	return got
}

func (r *attemptRig) allRefunds() []store.ProviderRefund {
	r.t.Helper()
	rows, _, _, err := r.svc.ListProviderRefunds(context.Background(), 0, false, "", "", 100)
	if err != nil {
		r.t.Fatal(err)
	}
	return rows
}

func TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	r.order("o1", 300000)
	r.pay("o1")
	for range 2 {
		if err := storetest.Returned(ctx, r.svc, "o1", "ret-1", 120000); err != nil {
			t.Fatal(err)
		}
	}
	r.wantRefund("return:ret-1", store.ProviderRefundRequested, 120000, 0)
	r.sweep()
	done := r.wantRefund("return:ret-1", store.ProviderRefundSucceeded, 120000, 1)
	if done.OrderID != "o1" || done.ProviderRef == "" || done.UnmatchedReason != 0 {
		t.Fatalf("refund %+v, want the order and the reference of the provider", done)
	}
	if err := storetest.Cancelled(ctx, r.svc, "o1"); err != nil {
		t.Fatal(err)
	}
	r.sweep()
	r.wantRefund("cancel:o1", store.ProviderRefundSucceeded, 180000, 1)
	tx, err := r.svc.GetPayment(ctx, "", "o1")
	if err != nil || len(tx.Refunds) != 2 {
		t.Fatalf("%+v, %v, want two refunds", tx, err)
	}
	for _, f := range tx.Refunds {
		if f.ProviderStatus != store.ProviderRefundSucceeded {
			t.Errorf("refund %s reads %v on the payment", f.ID, f.ProviderStatus)
		}
	}
	if n := len(r.allRefunds()); n != 2 {
		t.Fatalf("%d refunds at the provider, want 2", n)
	}
}

func TestARefundOfAPaymentWithoutAReceipt(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	for order, amount := range map[string]int64{"o1": 1000, "o2": 0} {
		if _, err := r.payments.CreateTransaction(ctx, store.PaymentTransaction{ID: "p-" + order, OrderID: order, BuyerID: "b", Amount: amount, Status: store.PaymentStatusPaid}); err != nil {
			t.Fatal(err)
		}
		if err := storetest.Cancelled(ctx, r.svc, order); err != nil {
			t.Fatal(err)
		}
	}
	for order, want := range map[string]string{"o1": "refused above_receipt", "o2": "booked "} {
		var got string
		if err := r.pool.QueryRow(ctx, `SELECT state || ' ' || code FROM payment_undos WHERE order_id = $1`, order).Scan(&got); err != nil || got != want {
			t.Errorf("%s: undo %q %v, want %q", order, got, err, want)
		}
	}
	if rows := r.allRefunds(); len(rows) != 0 {
		t.Fatalf("refunds %+v, want none", rows)
	}
}

func TestMoneyThatFitsNoOrderGoesBackInFull(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 700)
		a := r.start("o1", "o2")
		r.orders.orders["o2"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
		r.complete(a.ID, payment.MockPaid)
		r.complete(a.ID, payment.MockPaid)
		r.sweep()
		sums := map[store.UnmatchedReason]int64{}
		for _, row := range r.allRefunds() {
			r.wantRefund(row.ID, store.ProviderRefundSucceeded, row.Amount, 1)
			sums[row.UnmatchedReason] += row.Amount
		}
		if len(sums) != 2 || sums[store.UnmatchedOrderCancelled] != 700 || sums[store.UnmatchedDuplicatePayment] != 1700 {
			t.Fatalf("returned %v, want 700 of the cancelled order and the second payment of 1700", sums)
		}
		tx, err := r.svc.GetPayment(context.Background(), "", "o1")
		if err != nil || tx.Status != store.PaymentStatusPaid || len(tx.Refunds) != 0 {
			t.Fatalf("%+v, %v, want the paid order untouched", tx, err)
		}
	})
}

func TestRefundsOfOneReceiptStayWithinTheReceivedAmount(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	r.order("o1", 3000)
	r.order("o2", 2000)
	a := r.pay("o1", "o2")
	var wg sync.WaitGroup
	for i := range 12 {
		order := []string{"o1", "o2"}[i%2]
		wg.Go(func() {
			if err := storetest.Returned(ctx, r.twin, order, fmt.Sprintf("ret-%d", i), 900); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for _, order := range []string{"o1", "o2"} {
		if err := storetest.Cancelled(ctx, r.svc, order); err != nil {
			t.Fatal(err)
		}
	}
	var sum int64
	for _, row := range r.allRefunds() {
		sum += row.Amount
	}
	if sum != a.Amount {
		t.Fatalf("refunds of %d for a receipt of %d", sum, a.Amount)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE payment_transactions SET amount = amount + 500, status = $1 WHERE order_id = 'o1'`,
		store.PaymentStatusPartiallyRefunded); err != nil {
		t.Fatal(err)
	}
	if err := storetest.Returned(ctx, r.svc, "o1", "too-much", 500); err != nil {
		t.Fatal(err)
	}
	var code string
	if err := r.pool.QueryRow(ctx, `SELECT code FROM payment_undos WHERE undo_id = 'return:too-much'`).Scan(&code); err != nil || code != "above_receipt" {
		t.Fatalf("got %q %v, want above_receipt", code, err)
	}
	if tx, err := r.svc.GetPayment(ctx, "", "o1"); err != nil || tx.RefundedAmount != 3000 {
		t.Fatalf("%+v, %v, want nothing written by the refused refund", tx, err)
	}
}

func (r *attemptRig) owe(id string, amount int64) {
	r.t.Helper()
	r.attempts.(*fake.InMemoryAttemptStore).PutProviderRefund(store.ProviderRefund{
		ID: id, Provider: payment.MockProviderName, ProviderTxnID: "T1", Amount: amount,
		Status: store.ProviderRefundRequested, CreatedAt: r.clock.Now(),
	})
}

func TestATimeoutAfterTheProviderPaidRefundsOnce(t *testing.T) {
	r := memoryAttemptRig(t)
	r.owe("late", 50917)
	r.sweep()
	if got := r.wantRefund("late", store.ProviderRefundSent, 50917, 1); got.LastErrorCode != "NO_ANSWER" || got.Tries != 1 {
		t.Fatalf("refund %+v, want one try without an answer", got)
	}
	r.clock.add(2 * time.Minute)
	r.sweep()
	r.wantRefund("late", store.ProviderRefundSucceeded, 50917, 1)
}

func TestTwoReplicasSendARefundOnce(t *testing.T) {
	r := postgresAttemptRig(t)
	r.order("o1", 5000)
	r.pay("o1")
	if err := storetest.Cancelled(context.Background(), r.svc, "o1"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 10 {
		svc := r.svc
		if i%2 == 1 {
			svc = r.twin
		}
		wg.Go(func() {
			if err := svc.SweepRefunds(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	r.wantRefund("cancel:o1", store.ProviderRefundSucceeded, 5000, 1)
}

func (r *attemptRig) failRefund(id string, amount int64) {
	r.t.Helper()
	r.owe(id, amount)
	r.sweep()
	r.wantRefund(id, store.ProviderRefundSent, amount, 1)
	r.clock.add(30 * time.Second)
	r.sweep()
	r.wantRefund(id, store.ProviderRefundSent, amount, 1)
	for range 9 {
		r.clock.add(6 * time.Hour)
		r.sweep()
	}
	r.wantRefund(id, store.ProviderRefundFailed, amount, 10)
	r.clock.add(24 * time.Hour)
	r.sweep()
	r.wantRefund(id, store.ProviderRefundFailed, amount, 10)
}

func TestAFailedRefundWaitsForAnAdminAndSucceedsAfterARetry(t *testing.T) {
	ctx := context.Background()
	r := memoryAttemptRig(t)
	r.failRefund("refused", 20911)
	if _, err := r.svc.RetryProviderRefund(ctx, "refused", "", "fp"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.RetryProviderRefund(ctx, "refused", "", "fp"); !errors.Is(err, payment.ErrRefundNotFailed) {
		t.Fatalf("a second retry: %v, want ErrRefundNotFailed", err)
	}
	r.sweep()
	r.wantRefund("refused", store.ProviderRefundSucceeded, 20911, 11)
	if _, err := r.svc.RecordRefundPaidByHand(ctx, "refused", "bank transfer", "FT1", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrRefundNotFailed) {
		t.Fatalf("paid by hand after success: %v, want ErrRefundNotFailed", err)
	}
}

func TestASellerRefundThatTheProviderRefusesFailsAfterTenTriesAndSucceedsAfterARetry(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	r.order("o1", 300000)
	r.pay("o1")
	tx, err := r.svc.FindTransaction(ctx, "o1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storetest.Decided(ctx, r.svc, tx.ID, "R", 911); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		r.sweep()
		r.clock.add(6 * time.Hour)
	}
	if failed := r.wantRefund("rpc:R", store.ProviderRefundFailed, 911, 10); failed.Tries != 10 {
		t.Fatalf("refund %+v, want ten tries", failed)
	}
	if _, err := r.svc.RetryProviderRefund(ctx, "rpc:R", "", "fp"); err != nil {
		t.Fatal(err)
	}
	r.sweep()
	r.wantRefund("rpc:R", store.ProviderRefundSucceeded, 911, 11)
}

func TestARefundPaidByHandIsNeverSentAgain(t *testing.T) {
	ctx := context.Background()
	r := memoryAttemptRig(t)
	r.failRefund("by-hand", 20911)
	if _, err := r.svc.RecordRefundPaidByHand(ctx, "by-hand", "  ", "FT1", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrRefundNoteRequired) {
		t.Fatalf("without a note: %v", err)
	}
	got, err := r.svc.RecordRefundPaidByHand(ctx, "by-hand", " bank transfer 123 ", "FT1", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp")
	if err != nil || !got.PaidByHand || got.Status != store.ProviderRefundSucceeded || got.Note != "bank transfer 123" {
		t.Fatalf("%+v, %v, want the refund closed with the note", got, err)
	}
	r.clock.add(24 * time.Hour)
	r.sweep()
	r.wantRefund("by-hand", store.ProviderRefundSucceeded, 20911, 10)
}

func TestPayingByHandIsRefusedWhenTheProviderAlreadyPaid(t *testing.T) {
	ctx := context.Background()
	r := memoryAttemptRig(t)
	r.failRefund("paid-late", 20911)
	if _, err := r.mock.SendMockRefund(ctx, store.MockProviderRefund{ID: "paid-late"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.RecordRefundPaidByHand(ctx, "paid-late", "bank transfer", "FT1", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrRefundAlreadyPaid) {
		t.Fatalf("got %v, want ErrRefundAlreadyPaid", err)
	}
	r.sweep()
	if got := r.wantRefund("paid-late", store.ProviderRefundSucceeded, 20911, 11); got.PaidByHand {
		t.Fatal("recorded as paid by hand")
	}
}

type deafProvider struct{ payment.Provider }

func (deafProvider) QueryRefund(context.Context, payment.RefundOrder) (payment.RefundReport, error) {
	return payment.RefundReport{}, errors.New("timeout")
}

func TestPayingByHandWaitsForAnAnswerOfTheProvider(t *testing.T) {
	ctx := context.Background()
	r := memoryAttemptRig(t)
	r.failRefund("silent", 20911)
	deaf := newSvc(r.payments, nil, r.orders, nil, withAttempts(r.attempts), withOptions(payment.WithProvider(deafProvider{fixtureProvider()}), payment.WithClock(r.clock.Now)))
	if _, err := deaf.RecordRefundPaidByHand(ctx, "silent", "bank transfer", "FT1", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrProviderUnavailable) {
		t.Fatalf("got %v, want ErrProviderUnavailable", err)
	}
	r.wantRefund("silent", store.ProviderRefundFailed, 20911, 10)
}

func TestTheRefundListIsPagedAndFiltered(t *testing.T) {
	ctx := context.Background()
	r := postgresAttemptRig(t)
	for i := range 3 {
		id := fmt.Sprintf("o%d", i)
		r.order(id, 1000)
		a := r.pay(id)
		if i < 2 {
			r.complete(a.ID, payment.MockPaid)
		} else if err := storetest.Cancelled(ctx, r.svc, id); err != nil {
			t.Fatal(err)
		}
	}
	first, next, total, err := r.svc.ListProviderRefunds(ctx, 0, false, "", "", 2)
	if err != nil || len(first) != 2 || next == "" || total != 3 {
		t.Fatalf("%d rows, next %q, total %d, %v", len(first), next, total, err)
	}
	second, end, _, err := r.svc.ListProviderRefunds(ctx, 0, false, "", next, 2)
	if err != nil || len(second) != 1 || end != "" || second[0].ID != "cancel:o2" {
		t.Fatalf("second page %+v, next %q, %v", second, end, err)
	}
	unmatched, _, total, err := r.svc.ListProviderRefunds(ctx, store.ProviderRefundRequested, true, "", "", 10)
	if err != nil || len(unmatched) != 2 || total != 2 {
		t.Fatalf("unmatched %+v, total %d, %v", unmatched, total, err)
	}
	if rows, _, _, err := r.svc.ListProviderRefunds(ctx, store.ProviderRefundFailed, false, "", "", 10); err != nil || len(rows) != 0 {
		t.Fatalf("failed %+v, %v, want none", rows, err)
	}
	if _, _, _, err := r.svc.ListProviderRefunds(ctx, 0, false, "", "bad", 10); !errors.Is(err, payment.ErrInvalidPageToken) {
		t.Fatalf("got %v, want ErrInvalidPageToken", err)
	}
}

type scriptedProvider struct {
	payment.Provider
	sent, asked *payment.RefundState
}

func (p scriptedProvider) Refund(context.Context, payment.RefundOrder) (payment.RefundReport, error) {
	return payment.RefundReport{State: *p.sent, ProviderRef: "ref"}, nil
}

func (p scriptedProvider) QueryRefund(context.Context, payment.RefundOrder) (payment.RefundReport, error) {
	return payment.RefundReport{State: *p.asked, ProviderRef: "ref"}, nil
}

type stuckRig struct {
	*attemptRig
	sent, asked payment.RefundState
}

func newStuckRig(t *testing.T) *stuckRig {
	t.Helper()
	r := &stuckRig{attemptRig: postgresAttemptRig(t), sent: payment.RefundRefused, asked: payment.RefundRefused}
	r.order("o1", 300000)
	r.pay("o1")
	tx, err := r.svc.FindTransaction(context.Background(), "o1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storetest.Decided(context.Background(), r.svc, tx.ID, "R", 911); err != nil {
		t.Fatal(err)
	}
	r.svc = newSvc(r.payments, store.NewPostgresWalletRepository(r.pool, storetest.Money(r.pool)), r.orders, nil, withAttempts(r.attempts),
		withOptions(payment.WithProvider(scriptedProvider{fixtureProvider(), &r.sent, &r.asked}), payment.WithClock(r.clock.Now)))
	return r
}

func (r *stuckRig) tryTimes(n int) {
	r.t.Helper()
	for range n {
		r.clock.add(6 * time.Hour)
		if err := r.svc.SweepRefunds(context.Background()); err != nil {
			r.t.Fatal(err)
		}
	}
}

func TestAStuckTransferAndItsWaysOut(t *testing.T) {
	ctx := context.Background()
	r := newStuckRig(t)
	r.tryTimes(9)
	r.wantAnswers("rpc:R", onItsWay)
	r.tryTimes(1)
	r.wantAnswers("rpc:R", onItsWay, stuck)
	if _, err := r.svc.RetryProviderRefund(ctx, "rpc:R", "", "fp"); err != nil {
		t.Fatal(err)
	}
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay)
	r.tryTimes(9)
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay)
	r.tryTimes(1)
	got, err := r.svc.RecordRefundPaidByHand(ctx, "rpc:R", "bank transfer", "FT123", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp")
	if err != nil || got.BankReference != "FT123" {
		t.Fatalf("%+v, %v", got, err)
	}
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay, stuck, byHand)
}

func TestARefundThatTheProviderPaysIsOnItsWayAgain(t *testing.T) {
	ctx := context.Background()
	r := newStuckRig(t)
	r.tryTimes(10)
	r.asked = payment.RefundPending
	if _, err := r.svc.RecordRefundPaidByHand(ctx, "rpc:R", "bank transfer", "FT123", paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, "fp"); !errors.Is(err, payment.ErrRefundAlreadyPaid) {
		t.Fatalf("got %v, want ErrRefundAlreadyPaid", err)
	}
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay)
	r.asked = payment.RefundPaid
	r.tryTimes(1)
	r.wantAnswers("rpc:R", onItsWay, stuck, onItsWay, paidOut)
}
