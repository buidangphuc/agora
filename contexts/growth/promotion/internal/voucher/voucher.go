package voucher

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	spb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

const (
	discountTypePercent = store.DiscountTypePercent
	discountTypeFixed   = store.DiscountTypeFixed

	voucherScopeShop = store.VoucherScopeShop
)

const (
	defaultPageSize = 50

	maxPerUserLimit  = 1000
	myVouchersLimit  = 50
	maxSavedVouchers = 100
	defaultHoldTTL   = 15 * time.Minute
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
	logger       *slog.Logger
	nowFn        func() time.Time
	orders       OrderClient
	holdTTL      time.Duration
}

func New(
	vouchers store.VoucherRepository,
	reservations store.ReservationRepository,
	audit *auditx.Gate,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		vouchers:     vouchers,
		reservations: reservations,
		audit:        audit,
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

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// GetVoucher looks a voucher up by code.
func (s *Service) GetVoucher(ctx context.Context, code string) (store.Voucher, error) {
	v, err := s.vouchers.GetByCode(ctx, normalizeCode(code))
	if err == nil && !v.ArchivedAt.IsZero() {
		return store.Voucher{}, store.ErrVoucherNotFound
	}
	return v, err
}

func (s *Service) ListMyVouchers(ctx context.Context, userID string) ([]store.Voucher, error) {
	return s.vouchers.ListForUser(ctx, userID, s.nowFn(), myVouchersLimit)
}

var ErrEnded = errors.New("voucher has ended")

var ErrBoundToCaller = errors.New("voucher already belongs to the caller")

func (s *Service) SaveVoucher(ctx context.Context, userID, voucherID string) (store.Voucher, error) {
	v, err := s.vouchers.GetByID(ctx, voucherID)
	if err != nil {
		return store.Voucher{}, err
	}
	now := s.nowFn()
	switch {
	case !v.ArchivedAt.IsZero() || (v.OwnerUserID != "" && v.OwnerUserID != userID):
		return store.Voucher{}, store.ErrVoucherNotFound
	case v.OwnerUserID != "":
		return store.Voucher{}, ErrBoundToCaller
	case !v.Active:
		return store.Voucher{}, store.ErrVoucherInactive
	case !v.Runs(now):
		return store.Voucher{}, ErrEnded
	}
	if err := s.vouchers.Save(ctx, userID, v.ID, now, maxSavedVouchers); err != nil {
		if errors.Is(err, store.ErrSaveLimit) {
			err = refusal.With(err, map[string]string{"limit": refusal.Number(maxSavedVouchers)})
		}
		return store.Voucher{}, err
	}
	v.Saved = true
	return v, nil
}

func (s *Service) UnsaveVoucher(ctx context.Context, userID, voucherID string) error {
	return s.vouchers.Unsave(ctx, userID, voucherID)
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
