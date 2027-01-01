package payment_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type attemptRig struct {
	t        *testing.T
	svc      *payment.Service
	twin     *payment.Service
	payments store.PaymentRepository
	attempts store.AttemptStore
	orders   *mockOrderClient
	clock    *clock
	events   func(orderID string) int
	mock     store.MockProviderStore
	pool     *pgxpool.Pool

	ledger     *fake.InMemoryLedgerRepository
	settlement store.SettlementLedger
}

func eachAttemptBackend(t *testing.T, fn func(t *testing.T, r *attemptRig)) {
	t.Helper()
	t.Run("memory", func(t *testing.T) { fn(t, memoryAttemptRig(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, postgresAttemptRig(t)) })
}

func mockSet(t *testing.T) *mockdata.Set {
	t.Helper()
	set, err := mockdata.New(sdkconfig.MockData{Adapters: "payment-provider"}, "payment-provider")
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func memoryAttemptRig(t *testing.T) *attemptRig {
	t.Helper()
	repo := fake.NewInMemoryPaymentRepository()
	writer := fake.NewInMemoryTxWriter(repo)
	r := &attemptRig{t: t, payments: repo, attempts: fake.NewInMemoryAttemptStore(repo, writer), events: func(orderID string) int {
		n := 0
		for _, row := range writer.Rows() {
			if row.AggregateID == orderID {
				n++
			}
		}
		return n
	}}
	r.mock = fake.NewInMemoryMockProviderStore()
	provider := mustProvider(mockSet(t), r.mock)
	r.ledger = fake.NewInMemoryLedgerRepository()
	r.settlement = fake.NewInMemorySettlementLedger(repo, r.ledger)
	r.build(func(opts ...payment.Option) *payment.Service {
		return newSvc(repo, nil, r.orders, slog.New(slog.DiscardHandler), withWriter(writer), withAttempts(r.attempts),
			withLedger(r.ledger), withSettlement(r.settlement), withOptions(append(opts, payment.WithProvider(provider))...))
	})
	return r
}

func postgresAttemptRig(t *testing.T) *attemptRig {
	t.Helper()
	pool := migratedPool(t)
	ob := outboxStore(t, pool)
	repo := store.NewPostgresPaymentRepository(pool)
	r := &attemptRig{t: t, payments: repo, attempts: store.NewPgAttemptStore(pool, ob, events.UndoAnswerRow, storetest.Money(pool)), events: func(orderID string) int {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM payment_outbox_events WHERE aggregate_id = $1`, orderID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}}
	r.pool, r.mock = pool, store.NewPgMockProviderStore(pool)
	r.settlement = storetest.PostgresLedger(pool)
	provider := mustProvider(mockSet(t), r.mock)
	r.build(func(opts ...payment.Option) *payment.Service {
		return newSvc(repo, store.NewPostgresWalletRepository(pool, storetest.Money(pool)), r.orders, slog.New(slog.DiscardHandler),
			withWriter(store.NewPgTxWriter(pool, ob)), withAttempts(r.attempts),
			withLedger(store.NewPostgresLedgerRepository(pool)), withSettlement(r.settlement),
			withOptions(append(opts, payment.WithProvider(provider))...))
	})
	return r
}

func (r *attemptRig) build(newService func(...payment.Option) *payment.Service) {
	r.clock = &clock{now: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}
	r.orders = &mockOrderClient{orders: map[string]*orderv1.Order{}}
	r.svc = newService(payment.WithClock(r.clock.Now))
	r.twin = newService(payment.WithClock(r.clock.Now))
}

func (r *attemptRig) order(id string, total int64, change ...func(*orderv1.Order)) {
	o := &orderv1.Order{
		Id: id, BuyerId: "buyer-1", SellerId: "seller-" + id, TotalAmount: total, Currency: "VND", CheckoutId: "checkout-1",
		Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
		PaymentDueAt: timestamppb.New(r.clock.Now().Add(24 * time.Hour)),
	}
	for _, f := range change {
		f(o)
	}
	r.orders.orders[id] = o
}

func (r *attemptRig) start(orderIDs ...string) store.Attempt {
	r.t.Helper()
	got, err := r.svc.StartPayment(context.Background(), orderIDs, "buyer-1")
	if err != nil {
		r.t.Fatalf("start payment of %v: %v", orderIDs, err)
	}
	if got.Attempt == nil {
		r.t.Fatalf("start payment of %v opened no attempt: %+v", orderIDs, got)
	}
	return *got.Attempt
}

func (r *attemptRig) complete(attemptID string, outcome payment.MockOutcome) string {
	r.t.Helper()
	_, query, err := r.svc.CompleteMockPayment(context.Background(), attemptID, outcome)
	if err != nil {
		r.t.Fatalf("complete mock payment: %v", err)
	}
	return query
}

func (r *attemptRig) deliver(query string) int {
	r.t.Helper()
	answer, err := r.svc.HandleProviderCallback(context.Background(), payment.MockProviderName, payment.Callback{Method: "GET", Query: query})
	if err != nil {
		r.t.Fatalf("callback: %v", err)
	}
	return answer.Status
}

func (r *attemptRig) sweep() {
	r.t.Helper()
	if err := r.svc.SweepPayments(context.Background()); err != nil {
		r.t.Fatalf("sweep: %v", err)
	}
	if err := r.svc.SweepRefunds(context.Background()); err != nil {
		r.t.Fatalf("sweep refunds: %v", err)
	}
}

func (r *attemptRig) wantPayment(orderID string, status store.PaymentStatus, events int) {
	r.t.Helper()
	tx, err := r.payments.GetTransactionByOrderID(context.Background(), orderID)
	if err != nil {
		r.t.Fatalf("payment of %s: %v", orderID, err)
	}
	if tx.Status != status || r.events(orderID) != events {
		r.t.Fatalf("payment of %s: status %v with %d events, want %v with %d", orderID, tx.Status, r.events(orderID), status, events)
	}
}

func (r *attemptRig) wantAttempt(id string, status store.AttemptStatus) store.Attempt {
	r.t.Helper()
	a, err := r.svc.GetPaymentAttempt(context.Background(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	if a.Status != status {
		r.t.Fatalf("attempt %s is %s, want %s", id, a.Status, status)
	}
	return a
}

type looseMoney struct {
	reason store.UnmatchedReason
	amount int64
}

func (r *attemptRig) wantUnmatched(attemptID string, want ...looseMoney) {
	r.t.Helper()
	rows, err := r.attempts.UnmatchedMoney(context.Background(), attemptID)
	if err != nil {
		r.t.Fatal(err)
	}
	got := make([]looseMoney, 0, len(rows))
	for _, u := range rows {
		got = append(got, looseMoney{u.Reason, u.Amount})
	}
	if len(got) != len(want) {
		r.t.Fatalf("unmatched money %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			r.t.Fatalf("unmatched money %v, want %v", got, want)
		}
	}
}
