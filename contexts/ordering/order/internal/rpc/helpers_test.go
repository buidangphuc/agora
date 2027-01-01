package rpc_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func withPrincipal(ctx context.Context, p *commonv1.Principal) context.Context {
	typ := auth.TypeAnonymous
	switch p.GetType() {
	case commonv1.PrincipalType_PRINCIPAL_TYPE_USER:
		typ = auth.TypeUser
	case commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE:
		typ = auth.TypeService
	}
	return auth.WithPrincipal(ctx, auth.Principal{ID: p.GetId(), Type: typ, Scopes: p.GetScopes()})
}

type idlePromotion struct{}

func (idlePromotion) ValidateAndReserve(context.Context, *promotionv1.ValidateAndReserveRequest, ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle promotion fake")
}

func (idlePromotion) CommitReservation(context.Context, *promotionv1.CommitReservationRequest, ...grpc.CallOption) (*promotionv1.CommitReservationResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle promotion fake")
}

func (idlePromotion) ReleaseReservation(context.Context, *promotionv1.ReleaseReservationRequest, ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle promotion fake")
}

type idleFlash struct{}

func (idleFlash) GetActiveFlashSale(context.Context, *promotionv1.GetActiveFlashSaleRequest, ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error) {
	return &promotionv1.GetActiveFlashSaleResponse{}, nil
}

func (idleFlash) ReserveFlashSaleStock(context.Context, *promotionv1.ReserveFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.ReserveFlashSaleStockResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle flash fake")
}

func (idleFlash) CommitFlashSaleStock(context.Context, *promotionv1.CommitFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.CommitFlashSaleStockResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle flash fake")
}

func (idleFlash) ReleaseFlashSaleStock(context.Context, *promotionv1.ReleaseFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error) {
	return &promotionv1.ReleaseFlashSaleStockResponse{Released: true}, nil
}

type idleAddress struct {
	identityv1.AddressServiceClient
}

func newSvc(
	t testing.TB,
	orders store.OrderRepository,
	carts store.CartRepository,
	returns store.ReturnRepository,
	domain upstream.DomainClient,
	addrClient identityv1.AddressServiceClient,
	logger *slog.Logger,
	opts ...order.OrderServiceOption,
) *order.OrderService {
	t.Helper()
	if returns == nil {
		returns = fake.NewInMemoryReturnRepository()
	}
	if f, ok := returns.(interface{ SetOrderSource(store.OrderRepository) }); ok && orders != nil {
		f.SetOrderSource(orders)
	}
	if domain == nil {
		domain = upstreamtest.NewDomain(map[string]int32{})
	}
	if addrClient == nil {
		addrClient = idleAddress{}
	}
	var sh order.OrderShipper = unwiredShipper{}
	if wired, ok := orders.(order.OrderShipper); ok {
		sh = wired
	}
	opts = append([]order.OrderServiceOption{order.WithOrderShipper(sh)}, opts...)
	if pl, ok := orders.(store.OrderPlacer); ok {
		opts = append([]order.OrderServiceOption{order.WithOrderPlacer(pl)}, opts...)
	}
	all := append([]order.OrderServiceOption{
		order.WithSagaRepository(fake.NewInMemorySagaRepository()),
		order.WithPromotionClient(idlePromotion{}),
		order.WithOrderFlashSaleClient(idleFlash{}),
		order.WithXuClient(idleXu{}),
	}, opts...)
	svc, err := order.NewOrderService(orders, carts, returns, domain, addrClient, logger, all...)
	if err != nil {
		t.Fatalf("NewOrderService: %v", err)
	}
	return svc
}

func newCart(
	t testing.TB,
	repo store.CartRepository,
	orders store.OrderRepository,
	domain upstream.DomainClient,
	logger *slog.Logger,
	opts ...order.CartOption,
) *order.CartService {
	t.Helper()
	all := append([]order.CartOption{order.WithFlashSaleClient(idleFlash{})}, opts...)
	svc, err := order.NewCartService(repo, orders, domain, logger, all...)
	if err != nil {
		t.Fatalf("NewCartService: %v", err)
	}
	return svc
}

type flagsEvaluator = flags.Evaluator

type fakeFlags struct{ enabled bool }

func (f fakeFlags) BooleanEnabled(_ context.Context, _ string, _ bool, _ ...flags.EvalOption) bool {
	return f.enabled
}

type hcfg struct {
	audit auditx.Writer
	flags flags.Evaluator
}

type hopt func(*hcfg)

func withAudit(w auditx.Writer) hopt { return func(c *hcfg) { c.audit = w } }

func withFlags(e flags.Evaluator) hopt { return func(c *hcfg) { c.flags = e } }

func newHandler(t testing.TB, svc *order.OrderService, addr identityv1.AddressServiceClient, logger *slog.Logger, opts ...hopt) *rpc.OrderHandler {
	t.Helper()
	cfg := hcfg{audit: &fakeAudit{}, flags: fakeFlags{enabled: true}}
	for _, o := range opts {
		o(&cfg)
	}
	if addr == nil {
		addr = idleAddress{}
	}
	if logger == nil {
		logger = discardLogger()
	}
	h, err := rpc.NewOrderHandler(svc, addr, cfg.flags, auditx.NewGate(cfg.audit, logger), logger)
	if err != nil {
		t.Fatalf("NewOrderHandler: %v", err)
	}
	return h
}

func (idlePromotion) BindReservation(context.Context, *promotionv1.BindReservationRequest, ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle")
}

type unwiredShipper struct{}

func (unwiredShipper) ShipOrder(context.Context, string, []store.OrderStatus, store.Shipment) (store.Order, error) {
	return store.Order{}, errors.New("order shipper not wired in this test")
}

type idleXu struct{}

func (idleXu) GetXuBalance(context.Context, *promotionv1.GetXuBalanceRequest, ...grpc.CallOption) (*promotionv1.GetXuBalanceResponse, error) {
	return &promotionv1.GetXuBalanceResponse{}, nil
}

func (idleXu) HoldXu(context.Context, *promotionv1.HoldXuRequest, ...grpc.CallOption) (*promotionv1.HoldXuResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle xu fake")
}

func (idleXu) BindXu(context.Context, *promotionv1.BindXuRequest, ...grpc.CallOption) (*promotionv1.BindXuResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle xu fake")
}

func (idleXu) ReturnXu(context.Context, *promotionv1.ReturnXuRequest, ...grpc.CallOption) (*promotionv1.ReturnXuResponse, error) {
	return &promotionv1.ReturnXuResponse{}, nil
}

func (idleXu) ReleaseXu(context.Context, *promotionv1.ReleaseXuRequest, ...grpc.CallOption) (*promotionv1.ReleaseXuResponse, error) {
	return nil, status.Error(codes.Unimplemented, "idle xu fake")
}

func oneLine(price int64) []store.OrderItem {
	return []store.OrderItem{{ListingID: "lst_line", Quantity: 1, UnitPrice: price}}
}

func claimAmount(orderID, reason string, amount int64) *orderv1.CreateReturnRequestRequest {
	return &orderv1.CreateReturnRequestRequest{
		OrderId: orderID, Reason: reason, RefundAmount: amount, Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY,
		ReasonCode: orderv1.ReturnReason_RETURN_REASON_DAMAGED, RequestKey: uuid.NewString(),
	}
}

func claimUnits(orderID, reason string, lines []*orderv1.OrderItemUnits) *orderv1.CreateReturnRequestRequest {
	return &orderv1.CreateReturnRequestRequest{
		OrderId: orderID, Reason: reason, Lines: lines, Kind: orderv1.ReturnKind_RETURN_KIND_GOODS,
		ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, RequestKey: uuid.NewString(),
	}
}

func claimAll(orderID, reason string, items []store.OrderItem) *orderv1.CreateReturnRequestRequest {
	var lines []*orderv1.OrderItemUnits
	for _, item := range items {
		lines = append(lines, &orderv1.OrderItemUnits{OrderItemId: item.ID, Quantity: item.Quantity})
	}
	return claimUnits(orderID, reason, lines)
}

func claimFor(req *orderv1.CreateReturnRequestRequest, code orderv1.ReturnReason) *orderv1.CreateReturnRequestRequest {
	req.ReasonCode = code
	return req
}
