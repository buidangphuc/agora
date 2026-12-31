package order

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const platformHoldPrefix = "platform:"

func (s *OrderService) settleVoucherInline(ctx context.Context, o store.Order) {
	if o.VoucherSettleState == store.VoucherSettleNone {
		return
	}
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()
	_ = s.settleVoucher(bg, o)
}

func (s *OrderService) settleVoucher(ctx context.Context, o store.Order) error {
	if s.promo == nil {
		return nil
	}
	var err error
	switch o.VoucherSettleState {
	case store.VoucherSettleCommit:
		err = s.commitOrderVouchers(ctx, o)
	case store.VoucherSettleRelease:
		err = s.releaseOrderVouchers(ctx, o)
	default:
		return nil
	}
	if err != nil {
		s.logger.WarnContext(ctx, "voucher settlement failed; the lifecycle sweep retries it",
			"order_id", o.ID, "state", int(o.VoucherSettleState), "err", err)
		return err
	}
	s.clearVoucherSettleState(ctx, o)
	return nil
}

func (s *OrderService) clearVoucherSettleState(ctx context.Context, o store.Order) {
	if _, err := s.orderRepo.ClearVoucherSettleState(ctx, o.ID, o.VoucherSettleState); err != nil {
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
	resp, err := s.promo.CommitReservation(ctx, &promotionv1.CommitReservationRequest{ReservationId: reservationID})
	if err != nil {
		return fmt.Errorf("voucher commit %s: %w", reservationID, err)
	}
	if !resp.GetCommitted() {
		s.logger.WarnContext(ctx, "voucher commit refused; treating the hold as settled", "reservation_id", reservationID)
	}
	return nil
}

func (s *OrderService) releaseVoucherHold(ctx context.Context, reservationID string) error {
	resp, err := s.promo.ReleaseReservation(ctx, &promotionv1.ReleaseReservationRequest{ReservationId: reservationID})
	if err != nil {
		return fmt.Errorf("voucher release %s: %w", reservationID, err)
	}
	if !resp.GetReleased() {
		s.logger.WarnContext(ctx, "voucher release refused; treating the hold as settled", "reservation_id", reservationID)
	}
	return nil
}

func (s *OrderService) settleVouchers(ctx context.Context) {
	after := s.voucherCursor()
	defer func() { s.setVoucherCursor(after) }()
	mayWrap := after != (store.VoucherSettleCursor{})
	for ctx.Err() == nil {
		page, err := s.orderRepo.ListVoucherUnsettled(ctx, after, lifecycleBatch)
		if err == nil && len(page) == 0 && mayWrap {
			after = store.VoucherSettleCursor{}
			page, err = s.orderRepo.ListVoucherUnsettled(ctx, after, lifecycleBatch)
		}
		mayWrap = false
		if err != nil {
			s.logger.ErrorContext(ctx, "find orders owing a voucher call", "error", err)
			return
		}
		for _, o := range page {
			err := s.settleVoucher(ctx, o)
			after = store.VoucherSettleCursor{UpdatedAt: o.UpdatedAt, ID: o.ID}
			if isPromotionDown(err) {
				return
			}
		}
		if len(page) < lifecycleBatch {
			after = store.VoucherSettleCursor{}
			return
		}
	}
}

func (s *OrderService) voucherCursor() store.VoucherSettleCursor {
	s.voucherMu.Lock()
	defer s.voucherMu.Unlock()
	return s.owedVoucherAfter
}

func (s *OrderService) setVoucherCursor(c store.VoucherSettleCursor) {
	s.voucherMu.Lock()
	defer s.voucherMu.Unlock()
	s.owedVoucherAfter = c
}

func (s *OrderService) releaseRecordedHolds(ctx context.Context, sagaID string, holds []string, stopOn func(error) bool) error {
	if s.promo == nil {
		return nil
	}
	var failed error
	for _, id := range holds {
		if err := s.releaseVoucherHold(ctx, id); err != nil {
			s.logger.WarnContext(ctx, "voucher hold release failed; the sweep retries it", "saga_id", sagaID, "err", err)
			failed = err
			if stopOn(err) {
				return err
			}
			continue
		}
		if err := s.sagaRepo.ClearVoucherHold(ctx, sagaID, id); err != nil {
			s.logger.WarnContext(ctx, "failed to clear a released voucher hold", "saga_id", sagaID, "err", err)
			failed = err
		}
	}
	return failed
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
