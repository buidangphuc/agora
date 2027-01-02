package order

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

var (
	ErrEmptyCart             = errors.New("cart is empty")
	ErrInsufficientStock     = errors.New("insufficient stock for item")
	ErrSelfPurchase          = errors.New("cannot buy your own listing")
	ErrInvalidStatus         = errors.New("invalid order status transition")
	ErrInvalidRefundAmount   = errors.New("invalid refund amount")
	ErrUnauthorizedReturn    = errors.New("only buyer can request return for this order")
	ErrOrderCannotBeReturned = errors.New("order cannot be returned in current status")
	// ErrReturnWindowClosed: the completed order's return window has closed.
	ErrReturnWindowClosed  = errors.New("return window closed")
	ErrInvalidReturnStatus = errors.New("invalid return status transition")
	// ErrNothingToReturn: the order's non-rejected returns already cover its total.
	ErrNothingToReturn = errors.New("order has no returnable amount left")

	ErrAddressNotFound    = errors.New("address not found")
	ErrAddressChanged     = errors.New("address changed")
	ErrAddressUnavailable = errors.New("address service unavailable; please retry")
	ErrListingNotFound    = errors.New("listing not found")
)

type OrderShipper interface {
	ShipOrder(ctx context.Context, orderID string, allowedFrom []store.OrderStatus, s store.Shipment) (store.Order, error)
}

type OrderService struct {
	orderRepo    store.OrderRepository
	shipper      OrderShipper
	cartRepo     store.CartRepository
	returnRepo   store.ReturnRepository
	sagaRepo     store.SagaRepository
	domainClient upstream.DomainClient
	addrClient   identityv1.AddressServiceClient
	promo        PromotionClient
	orderFlash   OrderFlashClient
	xu           XuClient
	logger       *slog.Logger

	reservationTTL time.Duration
	returnWindow   time.Duration
	releaseCfg     releaseRetryConfig

	owedMu           sync.Mutex
	owedFlashAfter   store.OwedReleaseCursor
	owedVoucherAfter store.VoucherSettleCursor
	voucherMu        sync.Mutex
	owedXu           string
	owedMuStock      sync.Mutex
	owedStock        string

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

	parcelCode      func() (string, error)
	shipFromUnknown metric.Int64Counter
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

const defaultReturnWindow = 15 * 24 * time.Hour

// WithReturnWindow sets the window that order answers and refusals carry; it is the one of the order store.
func WithReturnWindow(d time.Duration) OrderServiceOption {
	return func(s *OrderService) { s.returnWindow = d }
}

func (s *OrderService) ReturnWindow() time.Duration { return s.returnWindow }

func NewOrderService(
	orderRepo store.OrderRepository,
	cartRepo store.CartRepository,
	returnRepo store.ReturnRepository,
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
		domainClient:   domainClient,
		addrClient:     addrClient,
		logger:         logger,
		reservationTTL: defaultReservationTTL,
		returnWindow:   defaultReturnWindow,
		releaseCfg:     releaseRetryConfig{}.withDefaults(),
		now:            time.Now,
		parcelCode:     func() (string, error) { return NewParcelCode(rand.Reader) },
	}
	shipFromUnknown, err := otel.Meter("order/handover").Int64Counter("order.ship_from_unknown",
		metric.WithDescription("Hand-overs refused because the place the order is sent from is not known"))
	if err != nil {
		otel.Handle(err)
	}
	s.shipFromUnknown = shipFromUnknown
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
