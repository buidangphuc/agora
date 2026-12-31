package rpc_test

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/upstream"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func principalCtx(id string, ptype auth.PrincipalType, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: ptype, Scopes: scopes})
}

func fixtureProvider() payment.Provider {
	set, err := mockdata.New(sdkconfig.MockData{Adapters: "payment-provider"}, "payment-provider")
	if err != nil {
		panic(err)
	}
	return mustProvider(set)
}

func liveProvider() payment.Provider {
	set, err := mockdata.New(sdkconfig.MockData{}, "payment-provider")
	if err != nil {
		panic(err)
	}
	return mustProvider(set)
}

func mustProvider(set *mockdata.Set) payment.Provider {
	p, err := payment.NewProvider(set, payment.MockProviderOptions{Secret: "test-only-mock-provider-secret", Store: fake.NewInMemoryMockProviderStore()})
	if err != nil {
		panic(err)
	}
	return p
}

type stores struct {
	payments   *fake.InMemoryPaymentRepository
	payRepo    store.PaymentRepository
	wallets    *fake.InMemoryWalletRepository
	ledger     *fake.InMemoryLedgerRepository
	writer     *fake.InMemoryTxWriter
	attempts   *fake.InMemoryAttemptStore
	settlement store.SettlementLedger
}

func newStores() *stores {
	payments := fake.NewInMemoryPaymentRepository()
	ledger := fake.NewInMemoryLedgerRepository()
	writer := fake.NewInMemoryTxWriter(payments)
	return &stores{
		payments:   payments,
		payRepo:    payments,
		wallets:    fake.NewInMemoryWalletRepository(ledger),
		ledger:     ledger,
		writer:     writer,
		attempts:   fake.NewInMemoryAttemptStore(payments, writer),
		settlement: fake.NewInMemorySettlementLedger(payments, ledger),
	}
}

func (s *stores) service(t testing.TB, orders upstream.OrderClient, opts ...payment.Option) *payment.Service {
	t.Helper()
	if orders == nil {
		orders = &mockOrderClient{orders: map[string]*orderv1.Order{}}
	}
	all := append([]payment.Option{payment.WithProvider(fixtureProvider())}, opts...)
	svc, err := payment.NewService(s.payRepo, s.wallets, orders, discardLogger(), s.writer, s.attempts, s.ledger, s.settlement, all...)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

type writerFunc func(ctx context.Context, ev auditx.Event) error

func (f writerFunc) WriteAuditEvent(ctx context.Context, ev auditx.Event) error { return f(ctx, ev) }

var permissiveAudit auditx.Writer = writerFunc(func(context.Context, auditx.Event) error { return nil })

type recordingGate struct {
	mu    sync.Mutex
	calls []string
	errFn func(sellerID string) error
}

func (g *recordingGate) Require(_ context.Context, sellerID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, sellerID)
	if g.errFn != nil {
		return g.errFn(sellerID)
	}
	return nil
}

func (g *recordingGate) Check(ctx context.Context, sellerID string) error {
	return g.Require(ctx, sellerID)
}

func (g *recordingGate) seen() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.calls...)
}

func newHandlerLogged(t testing.TB, svc *payment.Service, w auditx.Writer, logger *slog.Logger) *rpc.Handler {
	t.Helper()
	return newHandlerGated(t, svc, w, logger, &recordingGate{})
}

func newHandlerGated(t testing.TB, svc *payment.Service, w auditx.Writer, logger *slog.Logger, pg rpc.PayoutGate) *rpc.Handler {
	t.Helper()
	h, err := rpc.NewHandler(svc, auditx.NewGate(w, logger), pg, logger)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return h
}

func newHandler(t testing.TB, svc *payment.Service, w auditx.Writer) *rpc.Handler {
	t.Helper()
	return newHandlerLogged(t, svc, w, discardLogger())
}

func startServer(t testing.TB, h *rpc.Handler) paymentv1.PaymentServiceClient {
	t.Helper()
	srv := grpc.NewServer(grpc.UnaryInterceptor(auth.UnaryServerInterceptor()))
	rpc.Register(srv, h)
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return paymentv1.NewPaymentServiceClient(conn)
}

func (s *stores) receive(t *testing.T, paymentID string, amount int64) {
	t.Helper()
	s.payments.LinkReceipt(paymentID, "mock", "txn-"+paymentID, amount)
}
