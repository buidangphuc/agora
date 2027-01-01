package order_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

// recordingSagaRepo records the ids of the sagas it creates so a test can inspect
// one checkout attempt's reservations.
type recordingSagaRepo struct {
	store.SagaRepository
	mu  sync.Mutex
	ids []string
}

func (r *recordingSagaRepo) CreateSaga(ctx context.Context, s store.Saga) (store.Saga, bool, error) {
	got, created, err := r.SagaRepository.CreateSaga(ctx, s)
	if err == nil && created {
		r.mu.Lock()
		r.ids = append(r.ids, got.ID)
		r.mu.Unlock()
	}
	return got, created, err
}

func (r *recordingSagaRepo) sagaIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.ids...)
}

func (r *recordingSagaRepo) lastSagaID() string {
	ids := r.sagaIDs()
	if len(ids) == 0 {
		return ""
	}
	return ids[len(ids)-1]
}

func reserveReq(res store.Reservation) *listingv1.ReserveStockRequest {
	return &listingv1.ReserveStockRequest{ListingId: res.ListingID, VariantId: res.VariantID, Quantity: res.Quantity, ReservationId: res.ID}
}

// cancelWithoutRelease moves an order to Cancelled without releasing anything:
// a cancel that crashed right after its claim.
func cancelWithoutRelease(t *testing.T, orders store.OrderRepository, id string) {
	t.Helper()
	if _, err := orders.UpdateOrderStatusFrom(context.Background(), id, store.OrderStatusCancelled, []store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}, ""); err != nil {
		t.Fatal(err)
	}
}

func releaseReq(id string) *listingv1.ReleaseStockRequest {
	return &listingv1.ReleaseStockRequest{ReservationId: id}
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

func claimAmount(ctx context.Context, svc *order.OrderService, buyerID, orderID, reason string, amount int64) (store.OrderReturn, error) {
	return svc.CreateReturnRequest(ctx, buyerID, orderID, store.ClaimAsk{
		Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, Reason: orderv1.ReturnReason_RETURN_REASON_DAMAGED,
		Note: reason, Amount: amount, Key: uuid.NewString(),
	})
}

func claimAll(ctx context.Context, svc *order.OrderService, buyerID, orderID, reason string) (store.OrderReturn, error) {
	in, err := svc.ReadUndoInput(ctx, orderID)
	var items []store.OrderItem
	if err == nil {
		items = in.Order.Items
	} else if o, err := svc.GetOrder(ctx, orderID); err == nil {
		items = o.Items
	}
	ask := store.ClaimAsk{
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, Reason: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		Note: reason, Key: uuid.NewString(),
	}
	for _, item := range items {
		ask.Lines = append(ask.Lines, store.ClaimLine{ItemID: item.ID, Quantity: item.Quantity})
	}
	return svc.CreateReturnRequest(ctx, buyerID, orderID, ask)
}
