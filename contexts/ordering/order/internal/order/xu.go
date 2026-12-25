package order

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const (
	xuBalanceTimeout = time.Second
	promotionXuShort = "XU_SHORT"
)

var (
	ErrXuShort         = errors.New("not enough xu")
	ErrXuAmountChanged = errors.New("the amount to pay has changed")

	ErrXuFirstPurchaseNeeded = errors.New("xu can be used after a first completed order that cost money")
)

type XuClient interface {
	GetXuBalance(ctx context.Context, in *promotionv1.GetXuBalanceRequest, opts ...grpc.CallOption) (*promotionv1.GetXuBalanceResponse, error)
	HoldXu(ctx context.Context, in *promotionv1.HoldXuRequest, opts ...grpc.CallOption) (*promotionv1.HoldXuResponse, error)
	BindXu(ctx context.Context, in *promotionv1.BindXuRequest, opts ...grpc.CallOption) (*promotionv1.BindXuResponse, error)
	ReleaseXu(ctx context.Context, in *promotionv1.ReleaseXuRequest, opts ...grpc.CallOption) (*promotionv1.ReleaseXuResponse, error)
	ReturnXu(ctx context.Context, in *promotionv1.ReturnXuRequest, opts ...grpc.CallOption) (*promotionv1.ReturnXuResponse, error)
}

func WithXuClient(c XuClient) OrderServiceOption {
	return func(s *OrderService) {
		if !isNilClient(c) {
			s.xu = c
		}
	}
}

func WithXu(amount int64, expectedTotal *int64) CheckoutOption {
	return func(c *checkoutConfig) { c.xuAmount, c.expectedTotal = amount, expectedTotal }
}

func splitXu(amount int64, payable []int64) []int64 {
	shares := make([]int64, len(payable))
	total := new(big.Int)
	for _, p := range payable {
		total.Add(total, big.NewInt(p))
	}
	if amount <= 0 || total.Sign() <= 0 {
		return shares
	}
	fractions := make([]*big.Int, len(payable))
	left := amount
	for i, p := range payable {
		share, fraction := new(big.Int).QuoRem(new(big.Int).Mul(big.NewInt(amount), big.NewInt(p)), total, new(big.Int))
		shares[i], fractions[i] = share.Int64(), fraction
		left -= shares[i]
	}
	byFraction := make([]int, len(payable))
	for i := range byFraction {
		byFraction[i] = i
	}
	slices.SortStableFunc(byFraction, func(a, b int) int { return fractions[b].Cmp(fractions[a]) })
	for _, i := range byFraction[:left] {
		shares[i]++
	}
	return shares
}

func isXuShort(err error) bool {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == promotionXuShort {
			return true
		}
	}
	return false
}

func (s *OrderService) holdCheckoutXu(ctx context.Context, c *checkoutState) error {
	if c.xuAmount == 0 {
		return nil
	}
	if err := s.sagaRepo.SetXuHeld(ctx, c.sagaID, true); err != nil {
		return fmt.Errorf("record the xu hold: %w", err)
	}
	c.xuHeld = true
	req := &promotionv1.HoldXuRequest{CheckoutId: c.sagaID, UserId: c.buyerID}
	for _, g := range c.groups {
		req.Shares = append(req.Shares, &promotionv1.XuShare{OrderId: g.orderID, AmountXu: c.quoted[g.sellerID].xuAmount})
	}
	if _, err := s.xu.HoldXu(ctx, req); err != nil {
		if isXuShort(err) {
			return ErrXuShort
		}
		return fmt.Errorf("%w: hold xu: %w", ErrPromotionUnavailable, err)
	}
	return nil
}

func (s *OrderService) bindCheckoutXu(ctx context.Context, c *checkoutState) error {
	if !c.xuHeld {
		return nil
	}
	_, err := s.xu.BindXu(ctx, &promotionv1.BindXuRequest{CheckoutId: c.sagaID})
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.FailedPrecondition, codes.NotFound:
		return fmt.Errorf("%w: the xu hold ended: %w", ErrXuAmountChanged, err)
	default:
		return fmt.Errorf("%w: bind xu: %w", ErrPromotionUnavailable, err)
	}
}

func (s *OrderService) releaseCheckoutXu(ctx context.Context, sagaID string) error {
	if _, err := s.xu.ReleaseXu(ctx, &promotionv1.ReleaseXuRequest{
		Target: &promotionv1.ReleaseXuRequest_CheckoutId{CheckoutId: sagaID},
	}); err != nil {
		s.logger.WarnContext(ctx, "xu release failed; the sweep retries it", "saga_id", sagaID, "err", err)
		return err
	}
	if err := s.sagaRepo.SetXuHeld(ctx, sagaID, false); err != nil {
		s.logger.WarnContext(ctx, "failed to clear a released xu hold", "saga_id", sagaID, "err", err)
		return err
	}
	return nil
}

func (s *OrderService) releaseOrderXu(ctx context.Context, orderID string) error {
	if _, err := s.xu.ReleaseXu(ctx, &promotionv1.ReleaseXuRequest{
		Target: &promotionv1.ReleaseXuRequest_OrderId{OrderId: orderID},
	}); err != nil {
		s.logger.WarnContext(ctx, "xu release failed for a cancelled order; the sweep retries it", "order_id", orderID, "err", err)
		return err
	}
	if err := s.orderRepo.ClearXuReleaseOwed(ctx, orderID); err != nil {
		s.logger.ErrorContext(ctx, "failed to clear the xu release mark", "order_id", orderID, "err", err)
	}
	return nil
}

func (s *OrderService) sweepOwedXuReleases(ctx context.Context, cancelledBefore time.Time) (promotionDown bool, err error) {
	page, err := s.orderRepo.ListXuReleaseOwed(ctx, cancelledBefore, s.owedXuAfter, lifecycleBatch)
	if err == nil && len(page) == 0 && s.owedXuAfter != (store.OwedReleaseCursor{}) {
		s.owedXuAfter = store.OwedReleaseCursor{}
		page, err = s.orderRepo.ListXuReleaseOwed(ctx, cancelledBefore, s.owedXuAfter, lifecycleBatch)
	}
	if err != nil {
		return false, fmt.Errorf("find cancelled orders owing an xu release: %w", err)
	}
	for _, o := range page {
		if ctx.Err() != nil {
			return false, nil
		}
		err := s.sweepOrderXu(ctx, o.ID)
		s.owedXuAfter = store.OwedReleaseCursor{UpdatedAt: o.UpdatedAt, ID: o.ID}
		if isPromotionDown(err) {
			return true, nil
		}
	}
	if len(page) < lifecycleBatch {
		s.owedXuAfter = store.OwedReleaseCursor{}
	}
	return false, nil
}

func (s *OrderService) sweepOrderXu(ctx context.Context, orderID string) error {
	ctx, cancel := context.WithTimeout(ctx, s.releaseCfg.timeout)
	defer cancel()
	return s.releaseOrderXu(ctx, orderID)
}

func (s *OrderService) xuBalance(ctx context.Context, buyerID string) (balance int64, available bool) {
	ctx, cancel := context.WithTimeout(ctx, xuBalanceTimeout)
	defer cancel()
	resp, err := s.xu.GetXuBalance(ctx, &promotionv1.GetXuBalanceRequest{UserId: buyerID})
	if err != nil {
		s.logger.WarnContext(ctx, "xu balance not available for a preview", "err", err)
		return 0, false
	}
	return resp.GetBalanceXu(), true
}

func (s *OrderService) requireFirstPurchase(ctx context.Context, buyerID string) error {
	bought, err := s.orderRepo.HasMoneyPurchase(ctx, buyerID)
	if err != nil {
		return err
	}
	if !bought {
		return ErrXuFirstPurchaseNeeded
	}
	return nil
}
