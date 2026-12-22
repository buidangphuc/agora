package voucher

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	spb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auditx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	"github.com/buidangphuc/team-promotion/internal/store"
)

// Discount type / scope enum values (mirror platform.promotion.v1 without importing
// the wire enum into the domain logic).
const (
	discountTypePercent int32 = 1
	discountTypeFixed   int32 = 2

	voucherScopeShop int32 = 1
)

const (
	defaultPageSize = 50

	maxPerUserLimit   = 1000
	myVouchersLimit   = 50
	defaultHoldTTL    = 15 * time.Minute
	ReasonNotEligible = "VOUCHER_NOT_ELIGIBLE"
	ReasonPerUser     = "VOUCHER_PER_USER_LIMIT"
	ReasonQuota       = "voucher quota exhausted"
)

const grpcCodeUnavailable int32 = 14

type orderUnavailable struct{}

func (orderUnavailable) Error() string { return "order service unavailable" }

func (orderUnavailable) GRPCStatus() *status.Status {
	return status.FromProto(&spb.Status{Code: grpcCodeUnavailable, Message: "order service unavailable"})
}

var ErrOrderUnavailable error = orderUnavailable{}

type OrderClient interface {
	HasCompletedOrder(ctx context.Context, buyerID string) (bool, error)
}

type Service struct {
	vouchers     store.VoucherRepository
	reservations store.ReservationRepository
	audit        *auditx.Gate
	event        func(context.Context, store.Voucher) (outbox.Row, error)
	logger       *slog.Logger
	nowFn        func() time.Time
	orders       OrderClient
	holdTTL      time.Duration
}

func New(
	vouchers store.VoucherRepository,
	reservations store.ReservationRepository,
	audit *auditx.Gate,
	event func(context.Context, store.Voucher) (outbox.Row, error),
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		vouchers:     vouchers,
		reservations: reservations,
		audit:        audit,
		event:        event,
		logger:       logger,
		nowFn:        time.Now,
		holdTTL:      defaultHoldTTL,
	}
}

func (s *Service) WithOrderClient(c OrderClient) *Service {
	s.orders = c
	return s
}

func (s *Service) WithReservationTTL(d time.Duration) *Service {
	if d > 0 {
		s.holdTTL = d
	}
	return s
}

// GetVoucher looks a voucher up by code.
func (s *Service) GetVoucher(ctx context.Context, code string) (store.Voucher, error) {
	return s.vouchers.GetByCode(ctx, code)
}

func (s *Service) ListMyVouchers(ctx context.Context, userID string) ([]store.Voucher, error) {
	return s.vouchers.ListByOwner(ctx, userID, s.nowFn(), myVouchersLimit)
}

// ListVouchers returns a page of vouchers for a seller (empty = platform-scoped).
// The cursor is a stringified offset; nextCursor is empty when the page is last.
func (s *Service) ListVouchers(ctx context.Context, sellerID, cursor string, pageSize int32) ([]store.Voucher, string, error) {
	limit := int(pageSize)
	if limit <= 0 || limit > 200 {
		limit = defaultPageSize
	}
	offset := 0
	if cursor != "" {
		if n, err := strconv.Atoi(cursor); err == nil && n >= 0 {
			offset = n
		}
	}
	// Fetch one extra to detect whether a further page exists.
	items, err := s.vouchers.List(ctx, sellerID, limit+1, offset)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = strconv.Itoa(offset + limit)
	}
	return items, next, nil
}

const maxPageSize = 200

func (s *Service) ListMyShopVouchers(ctx context.Context, sellerID, cursor string, pageSize int32) ([]store.Voucher, string, error) {
	if sellerID == "" {
		return nil, "", nil
	}
	limit := int(pageSize)
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset := 0
	if cursor != "" {
		if n, err := strconv.Atoi(cursor); err == nil && n >= 0 {
			offset = n
		}
	}
	items, err := s.vouchers.List(ctx, sellerID, limit+1, offset)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = strconv.Itoa(offset + limit)
	}
	return items, next, nil
}
