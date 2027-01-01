package payment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const payoutDebtor = "seller-debt"

type payoutRig struct {
	svc      *payment.Service
	payments store.PaymentRepository
	wallets  store.WalletRepository
	ledger   store.LedgerRepository
	settle   store.SettlementLedger
	pool     *pgxpool.Pool
}

func newPayoutRig(t *testing.T) payoutRig {
	t.Helper()
	pool := migratedPool(t)
	r := payoutRig{
		payments: store.NewPostgresPaymentRepository(pool),
		wallets:  store.NewPostgresWalletRepository(pool, storetest.Money(pool)),
		ledger:   store.NewPostgresLedgerRepository(pool),
		settle:   storetest.PostgresLedger(pool),
		pool:     pool,
	}
	r.svc = newSvc(r.payments, r.wallets, nil, nil, withLedger(r.ledger),
		withSettlement(r.settle))
	return r
}

func (r payoutRig) sale(t *testing.T, order string, amount int64, released bool) {
	t.Helper()
	ctx := context.Background()
	tx, err := r.payments.CreateTransaction(ctx, store.PaymentTransaction{ID: "tx-" + order, OrderID: order, BuyerID: "buyer", Amount: amount})
	if err != nil {
		t.Fatalf("create transaction: %v", err)
	}
	if _, err := r.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK-REF"); err != nil {
		t.Fatalf("pay: %v", err)
	}
	if err := storetest.Receipt(ctx, r.pool, tx); err != nil {
		t.Fatalf("receipt: %v", err)
	}
	if err := storetest.Write(ctx, r.pool, storetest.Sale(order, payoutDebtor, amount)); err != nil {
		t.Fatalf("credit: %v", err)
	}
	if !released {
		return
	}
	if err := r.settle.ReleaseOrder(ctx, order, payoutDebtor, time.Now()); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func (r payoutRig) refund(t *testing.T, order string, amount int64) {
	t.Helper()
	if _, err := storetest.Decided(context.Background(), r.svc, order, "refund-"+order, amount); err != nil {
		t.Fatalf("refund: %v", err)
	}
}

func (r payoutRig) request(t *testing.T, key string, amount int64) string {
	t.Helper()
	p, err := r.svc.RequestPayout(context.Background(), payoutDebtor, amount, "VCB", "0123456789", "NGUYEN VAN A", key)
	if err != nil {
		t.Fatalf("request payout %s: %v", key, err)
	}
	return p.ID
}

func (r payoutRig) resolve(id string, outcome store.PayoutStatus) (store.PayoutResolution, error) {
	return decide(r.svc, id, outcome)
}

func (r payoutRig) mustResolve(t *testing.T, id string, outcome store.PayoutStatus) {
	t.Helper()
	got, err := r.resolve(id, outcome)
	if err != nil || got.Status != outcome {
		t.Fatalf("resolve %d: %+v err=%v", outcome, got, err)
	}
}

func (r payoutRig) wantShort(t *testing.T, id string) {
	t.Helper()
	if _, err := r.resolve(id, store.PayoutStatusCompleted); !errors.Is(err, payment.ErrSellerBalanceShort) {
		t.Fatalf("COMPLETED of a payout the balance does not cover: err = %v, want ErrSellerBalanceShort", err)
	}
	p, err := r.wallets.GetPayoutRequest(context.Background(), id)
	if err != nil || p.Status != store.PayoutStatusPending || !p.ResolvedAt.IsZero() {
		t.Fatalf("payout after the refusal = %+v err=%v, want it PENDING and untouched", p, err)
	}
}

func (r payoutRig) wantBalance(t *testing.T, want int64) {
	t.Helper()
	if got, err := r.ledger.Balance(context.Background(), payoutDebtor); err != nil || got != want {
		t.Fatalf("balance = %d err=%v, want %d", got, err, want)
	}
}

const released = true

func TestResolvePayoutRefusesCompletedAfterTheMoneyWasRefunded(t *testing.T) {
	r := newPayoutRig(t)
	r.sale(t, "o-1", 100, released)
	id := r.request(t, "k-1", 100)
	r.refund(t, "o-1", 100)
	r.wantBalance(t, -100)
	r.wantShort(t, id)
	r.mustResolve(t, id, store.PayoutStatusRejected)
	r.wantBalance(t, 0)
}

func TestResolvePayoutHeldSaleDoesNotCoverTheDebt(t *testing.T) {
	r := newPayoutRig(t)
	r.sale(t, "o-1", 100, released)
	id := r.request(t, "k-1", 100)
	r.refund(t, "o-1", 100)
	r.sale(t, "o-2", 200, false)
	r.wantBalance(t, 100)
	r.wantShort(t, id)
}

func TestResolvePayoutRejectingOneMakesTheOtherCompletable(t *testing.T) {
	r := newPayoutRig(t)
	r.sale(t, "o-1", 100, released)
	first := r.request(t, "k-1", 50)
	second := r.request(t, "k-2", 50)
	r.refund(t, "o-1", 50)
	r.wantShort(t, second)
	r.mustResolve(t, first, store.PayoutStatusRejected)
	r.mustResolve(t, second, store.PayoutStatusCompleted)
	r.wantBalance(t, 0)
}

func TestResolvePayoutRepeatOfCompletedIsNotChecked(t *testing.T) {
	r := newPayoutRig(t)
	r.sale(t, "o-1", 100, released)
	id := r.request(t, "k-1", 100)
	r.mustResolve(t, id, store.PayoutStatusCompleted)
	r.refund(t, "o-1", 100)
	r.mustResolve(t, id, store.PayoutStatusCompleted)
	r.wantBalance(t, -100)
}

func decide(svc *payment.Service, id string, outcome store.PayoutStatus) (store.PayoutResolution, error) {
	ctx := context.Background()
	d := store.PayoutDecision{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED, ActorFP: "fp"}
	if outcome == store.PayoutStatusRejected {
		d.Outcome, d.RejectReason = paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER
		return svc.ResolvePayout(ctx, id, d)
	}
	got, err := svc.ResolvePayout(ctx, id, d)
	if !errors.Is(err, payment.ErrPayoutStateChanged) {
		return got, err
	}
	if _, err := svc.ResolvePayout(ctx, id, store.PayoutDecision{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED, ActorFP: "fp"}); err != nil {
		return store.PayoutResolution{}, err
	}
	return svc.ResolvePayout(ctx, id, d)
}
