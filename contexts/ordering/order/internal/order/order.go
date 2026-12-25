package order

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var (
	ErrEmptyCart             = errors.New("cart is empty")
	ErrInsufficientStock     = errors.New("insufficient stock for item")
	ErrSelfPurchase          = errors.New("cannot buy your own listing")
	ErrInvalidStatus         = errors.New("invalid order status transition")
	ErrInvalidReturnReason   = errors.New("return reason is required")
	ErrInvalidRefundAmount   = errors.New("invalid refund amount")
	ErrUnauthorizedReturn    = errors.New("only buyer can request return for this order")
	ErrOrderCannotBeReturned = errors.New("order cannot be returned in current status")
	// ErrReturnWindowClosed: the completed order's return window has closed.
	ErrReturnWindowClosed  = errors.New("return window closed")
	ErrInvalidReturnStatus = errors.New("invalid return status transition")
	// ErrNothingToReturn: the order's non-rejected returns already cover its total.
	ErrNothingToReturn = errors.New("order has no returnable amount left")
	// ErrNotPaidOnline: a return of an order with no paid_at (never paid through
	// the payment service, e.g. cash on delivery) cannot be moved to REFUNDED.
	ErrNotPaidOnline = errors.New("order was not paid online; cash-on-delivery refunds are handled outside the system")

	ErrAddressNotFound    = errors.New("address not found")
	ErrAddressChanged     = errors.New("address changed")
	ErrAddressUnavailable = errors.New("address service unavailable; please retry")
	ErrListingNotFound    = errors.New("listing not found")
)

type OrderShipper interface {
	ShipOrder(ctx context.Context, orderID string, allowedFrom []store.OrderStatus, s store.Shipment) (store.Order, store.Shipment, error)
}

type OrderService struct {
	orderRepo    store.OrderRepository
	shipper      OrderShipper
	cartRepo     store.CartRepository
	returnRepo   store.ReturnRepository
	shipmentRepo store.ShipmentRepository
	sagaRepo     store.SagaRepository
	domainClient upstream.DomainClient
	addrClient   identityv1.AddressServiceClient
	promo        PromotionClient
	orderFlash   OrderFlashClient
	xu           XuClient
	logger       *slog.Logger

	reservationTTL time.Duration
	releaseCfg     releaseRetryConfig

	owedMu         sync.Mutex
	owedFlashAfter store.OwedReleaseCursor
	owedXuAfter    store.OwedReleaseCursor
	owedReturnXu   string

	// placer places a checkout's orders and binds their reservations atomically
	// (design D6). Resolved in NewOrderService.
	placer store.OrderPlacer

	codFlags store.CodFlagRepository

	// paymentDeadline is how long an online-pay order may stay unpaid; snapshotted
	// into each order at placement. Zero disables the deadline.
	paymentDeadline time.Duration

	// paymentReminderBefore is how long before the deadline the reminder is emitted.
	paymentReminderBefore time.Duration

	// now is the wall clock used by the return-window gate.
	now func() time.Time
}

// WithClock replaces the service's wall clock (used by the return-window gate).
func WithClock(now func() time.Time) OrderServiceOption {
	return func(s *OrderService) { s.now = now }
}

func WithOrderShipper(sh OrderShipper) OrderServiceOption {
	return func(s *OrderService) { s.shipper = sh }
}

// WithPaymentDeadline sets the unpaid-order deadline applied to every non-COD
// order at placement.
func WithPaymentDeadline(d time.Duration) OrderServiceOption {
	return func(s *OrderService) { s.paymentDeadline = d }
}

func NewOrderService(
	orderRepo store.OrderRepository,
	cartRepo store.CartRepository,
	returnRepo store.ReturnRepository,
	shipmentRepo store.ShipmentRepository,
	domainClient upstream.DomainClient,
	addrClient identityv1.AddressServiceClient,
	logger *slog.Logger,
	opts ...OrderServiceOption,
) (*OrderService, error) {
	if logger == nil {
		logger = slog.Default()
	}
	s := &OrderService{
		orderRepo:      orderRepo,
		cartRepo:       cartRepo,
		returnRepo:     returnRepo,
		shipmentRepo:   shipmentRepo,
		domainClient:   domainClient,
		addrClient:     addrClient,
		logger:         logger,
		reservationTTL: defaultReservationTTL,
		releaseCfg:     releaseRetryConfig{}.withDefaults(),
		now:            time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	for _, dep := range []struct {
		name  string
		isNil bool
	}{
		{"saga repository", s.sagaRepo == nil},
		{"promotion client", s.promo == nil},
		{"flash sale client", s.orderFlash == nil},
		{"xu client", s.xu == nil},
		{"listing client", isNilClient(domainClient)},
		{"address client", isNilClient(addrClient)},
		{"return repository", isNilClient(returnRepo)},
		{"shipment repository", isNilClient(shipmentRepo)},
		{"order shipper", s.shipper == nil},
	} {
		if dep.isNil {
			return nil, fmt.Errorf("order service: %s is required", dep.name)
		}
	}
	if s.placer == nil {
		s.placer = sequentialPlacer{orders: orderRepo, sagas: s.sagaRepo}
	}
	// The in-memory saga store answers "reservations of Cancelled orders" through
	// the order store (Postgres joins); bind it for local/test wiring.
	if b, ok := s.sagaRepo.(interface{ BindOrders(store.OrderReader) }); ok && orderRepo != nil {
		b.BindOrders(orderRepo)
	}
	return s, nil
}

func isNilClient(c any) bool {
	if c == nil {
		return true
	}
	v := reflect.ValueOf(c)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

func (s *OrderService) GetOrder(ctx context.Context, id string) (store.Order, error) {
	return s.orderRepo.GetOrder(ctx, id)
}

func (s *OrderService) ListBuyerOrders(ctx context.Context, buyerID string, statusFilter int32) ([]store.Order, error) {
	return s.orderRepo.ListBuyerOrders(ctx, buyerID, statusFilter)
}

func (s *OrderService) HasCompletedOrder(ctx context.Context, buyerID string) (bool, error) {
	return s.orderRepo.HasCompletedOrder(ctx, buyerID)
}

func (s *OrderService) ListSellerOrders(ctx context.Context, sellerID string, f store.SellerOrdersFilter) (store.SellerOrdersResult, error) {
	return s.orderRepo.ListSellerOrders(ctx, sellerID, f)
}

// UpdateOrderStatus applies a status change requested through the
// UpdateOrderStatus RPC by an actor class (the handler resolves it: the order's
// seller, or an admin acting as seller). Cancelling is never possible here (it
// goes through CancelOrder so stock is released). Shipping creates the shipment
// like CreateShipment, with no carrier: the caller names none. A target the class may never
// request is ErrActorForbidden; a permitted target from the wrong status is
// ErrInvalidStatus, decided by the compare-and-set write itself.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id string, actor Actor, to store.OrderStatus, trackingNumber string) (store.Order, error) {
	if to == store.OrderStatusCancelled {
		return store.Order{}, ErrActorForbidden
	}
	// Buyer and system rows exist for ConfirmReceipt and the sweep; this RPC
	// resolves only the seller and admin classes.
	if actor == ActorBuyer || actor == ActorSystem {
		return store.Order{}, ErrActorForbidden
	}
	from := AllowedFrom(to, actor)
	if len(from) == 0 {
		return store.Order{}, ErrActorForbidden
	}
	var updated store.Order
	var err error
	if to == store.OrderStatusShipped {
		updated, _, err = s.shipOrder(ctx, id, "", trackingNumber, from)
	} else {
		updated, err = s.orderRepo.UpdateOrderStatusFrom(ctx, id, to, from, trackingNumber,
			store.WithCompletedBy(int32(orderv1.CompletedBy_COMPLETED_BY_SELLER)))
	}
	if errors.Is(err, store.ErrStatusConflict) {
		return store.Order{}, fmt.Errorf("%w: order cannot move to %v from its current status", ErrInvalidStatus, to)
	}
	if err == nil && to == store.OrderStatusCompleted {
		s.settleVoucherInline(ctx, updated)
	}
	return updated, err
}

// ConfirmReceipt completes a Shipped order on the buyer's behalf. The caller
// (handler) has already checked the principal is the order's buyer. The
// compare-and-set from Shipped is the single winner, so concurrent confirms emit
// one OrderCompleted; every loser gets ErrInvalidStatus. An open return does not
// block completion.
func (s *OrderService) ConfirmReceipt(ctx context.Context, id string) (store.Order, error) {
	updated, err := s.orderRepo.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCompleted,
		AllowedFrom(store.OrderStatusCompleted, ActorBuyer), "",
		store.WithCompletedBy(int32(orderv1.CompletedBy_COMPLETED_BY_BUYER)))
	if errors.Is(err, store.ErrStatusConflict) {
		return store.Order{}, fmt.Errorf("%w: order is not shipped", ErrInvalidStatus)
	}
	if err == nil {
		s.settleVoucherInline(ctx, updated)
	}
	return updated, err
}

type userObligationsStore interface {
	UserObligations(ctx context.Context, userID string) (store.UserObligations, error)
}

func (s *OrderService) UserObligations(ctx context.Context, userID string) (store.UserObligations, error) {
	r, ok := s.orderRepo.(userObligationsStore)
	if !ok {
		return store.UserObligations{}, errors.New("order repository does not support user obligations")
	}
	return r.UserObligations(ctx, userID)
}
