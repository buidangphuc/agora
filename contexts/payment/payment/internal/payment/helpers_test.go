package payment_test

import (
	"log/slog"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/upstream"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

type svcParts struct {
	writer     store.PaymentTxWriter
	attempts   store.AttemptStore
	ledger     store.LedgerRepository
	settlement store.SettlementLedger
	options    []payment.Option
}

type svcOpt func(*svcParts)

func withLedger(l store.LedgerRepository) svcOpt { return func(p *svcParts) { p.ledger = l } }
func withAttempts(a store.AttemptStore) svcOpt {
	return func(p *svcParts) { p.attempts = a }
}
func withWriter(w store.PaymentTxWriter) svcOpt { return func(p *svcParts) { p.writer = w } }
func withOptions(o ...payment.Option) svcOpt {
	return func(p *svcParts) { p.options = append(p.options, o...) }
}

func withSettlement(s store.SettlementLedger) svcOpt { return func(p *svcParts) { p.settlement = s } }

func newSvc(payments store.PaymentRepository, wallet store.WalletRepository, orders upstream.OrderClient, logger *slog.Logger, opts ...svcOpt) *payment.Service {
	parts := &svcParts{}
	for _, o := range opts {
		o(parts)
	}
	mem, _ := payments.(*fake.InMemoryPaymentRepository)
	if payments == nil {
		mem = fake.NewInMemoryPaymentRepository()
		payments = mem
	}
	if mem == nil {
		mem = fake.NewInMemoryPaymentRepository()
	}
	if orders == nil {
		orders = &mockOrderClient{orders: map[string]*orderv1.Order{}}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if parts.writer == nil {
		parts.writer = fake.NewInMemoryTxWriter(mem)
	}
	if parts.attempts == nil {
		stored := mem
		if w, ok := parts.writer.(*fake.InMemoryTxWriter); ok {
			stored = w.Payments()
		}
		parts.attempts = fake.NewInMemoryAttemptStore(stored, parts.writer)
	}
	if parts.ledger == nil {
		parts.ledger = fake.NewInMemoryLedgerRepository()
	}
	if wallet == nil {
		mled, _ := parts.ledger.(*fake.InMemoryLedgerRepository)
		wallet = fake.NewInMemoryWalletRepository(mled)
	}
	if parts.settlement == nil {
		mled, ok := parts.ledger.(*fake.InMemoryLedgerRepository)
		if !ok {
			mled = fake.NewInMemoryLedgerRepository()
		}
		parts.settlement = fake.NewInMemorySettlementLedger(mem, mled)
	}
	svc, err := payment.NewService(payments, wallet, orders, logger, parts.writer, parts.attempts, parts.ledger, parts.settlement, append([]payment.Option{payment.WithProvider(fixtureProvider())}, parts.options...)...)
	if err != nil {
		panic(err)
	}
	return svc
}

func fixtureProvider() payment.Provider {
	set, err := mockdata.New(sdkconfig.MockData{Adapters: "payment-provider"}, "payment-provider")
	if err != nil {
		panic(err)
	}
	return mustProvider(set, fake.NewInMemoryMockProviderStore())
}

const mockSecret = "test-only-mock-provider-secret"

func mustProvider(set *mockdata.Set, payments store.MockProviderStore) payment.Provider {
	p, err := payment.NewProvider(set, payment.MockProviderOptions{Secret: mockSecret, Store: payments})
	if err != nil {
		panic(err)
	}
	return p
}
