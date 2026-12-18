package order

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	promotionv1 "github.com/buidangphuc/team-order/generated/platform/promotion/v1"
	"github.com/buidangphuc/team-order/internal/store"
)

const platformHoldPrefix = "platform:"

func (s *OrderService) settleVoucherInline(ctx context.Context, o store.Order) {
	if o.VoucherSettleState == store.VoucherSettleNone {
		return
	}
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()
	s.settleVoucher(bg, o)
}

func (s *OrderService) settleVoucher(ctx context.Context, o store.Order) {
	if s.promo == nil {
		return
	}
	var err error
	switch o.VoucherSettleState {
	case store.VoucherSettleCommit:
		err = s.commitOrderVouchers(ctx, o)
	case store.VoucherSettleRelease:
		err = s.releaseOrderVouchers(ctx, o)
	default:
		return
	}
	if err != nil {
		s.logger.WarnContext(ctx, "voucher settlement failed; the lifecycle sweep retries it",
			"order_id", o.ID, "state", int(o.VoucherSettleState), "err", err)
		return
	}
	s.clearVoucherSettleState(ctx, o)
}

func (s *OrderService) clearVoucherSettleState(ctx context.Context, o store.Order) {
	repo, ok := s.orderRepo.(store.VoucherSettleStore)
	if !ok {
		return
	}
	if _, err := repo.ClearVoucherSettleState(ctx, o.ID, o.VoucherSettleState); err != nil {
		s.logger.WarnContext(ctx, "failed to clear the voucher settle state",
			"order_id", o.ID, "err", err)
	}
}

func (s *OrderService) commitOrderVouchers(ctx context.Context, o store.Order) error {
	if o.VoucherCode != "" {
		if err := s.commitVoucherHold(ctx, o.ID); err != nil {
			return err
		}
	}
	if o.PlatformVoucherCode != "" && o.CheckoutID != "" {
		if err := s.commitVoucherHold(ctx, platformHoldPrefix+o.CheckoutID); err != nil {
			return err
		}
	}
	return nil
}

func (s *OrderService) releaseOrderVouchers(ctx context.Context, o store.Order) error {
	if o.VoucherCode != "" {
		if err := s.releaseVoucherHold(ctx, o.ID); err != nil {
			return err
		}
	}
	return s.releasePlatformVoucherIfCheckoutCancelled(ctx, o)
}

func (s *OrderService) commitVoucherHold(ctx context.Context, reservationID string) error {
	_, err := s.promo.CommitReservation(ctx, &promotionv1.CommitReservationRequest{ReservationId: reservationID})
	return s.settledOrErr(ctx, "commit", reservationID, err)
}

func (s *OrderService) releaseVoucherHold(ctx context.Context, reservationID string) error {
	_, err := s.promo.ReleaseReservation(ctx, &promotionv1.ReleaseReservationRequest{ReservationId: reservationID})
	return s.settledOrErr(ctx, "release", reservationID, err)
}

func (s *OrderService) settledOrErr(ctx context.Context, op, reservationID string, err error) error {
	if err == nil {
		return nil
	}
	if status.Code(err) == codes.FailedPrecondition {
		s.logger.WarnContext(ctx, "voucher "+op+" refused; treating the hold as settled",
			"reservation_id", reservationID, "err", err)
		return nil
	}
	return fmt.Errorf("voucher %s %s: %w", op, reservationID, err)
}

func (s *OrderService) settleVouchers(ctx context.Context) {
	repo, ok := s.orderRepo.(store.VoucherSettleStore)
	if !ok {
		return
	}
	due, err := repo.ListVoucherUnsettled(ctx, lifecycleBatch)
	if err != nil {
		s.logger.ErrorContext(ctx, "find orders owing a voucher call", "error", err)
		return
	}
	for _, o := range due {
		s.settleVoucher(ctx, o)
	}
}

type voucherBind struct {
	reservationID string
	orderID       string
}

func bindingsFor(groups []*sellerGroup, holds []string) []voucherBind {
	if len(groups) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(holds))
	var out []voucherBind
	for _, id := range holds {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		orderID := id
		if strings.HasPrefix(id, platformHoldPrefix) {
			orderID = groups[0].orderID
		}
		out = append(out, voucherBind{reservationID: id, orderID: orderID})
	}
	return out
}

func (s *OrderService) bindVouchers(ctx context.Context, binds []voucherBind) error {
	for _, b := range binds {
		resp, err := s.promo.BindReservation(ctx, &promotionv1.BindReservationRequest{ReservationId: b.reservationID, OrderId: b.orderID})
		switch {
		case err == nil && resp.GetBound():
			continue
		case err == nil:
			return fmt.Errorf("%w: voucher hold was not bound", ErrVoucherRejected)
		case status.Code(err) == codes.FailedPrecondition || status.Code(err) == codes.NotFound:
			return fmt.Errorf("%w: voucher hold cannot be bound: %w", ErrVoucherRejected, err)
		default:
			return fmt.Errorf("%w: bind voucher hold: %w", ErrPromotionUnavailable, err)
		}
	}
	return nil
}
