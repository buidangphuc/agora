package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *OrderService) RecordGoodsBack(ctx context.Context, sellerID, returnID string, lines []store.ClaimLine) (orderv1.UndoStockState, error) {
	none := orderv1.UndoStockState_UNDO_STOCK_STATE_UNSPECIFIED
	ret, err := s.returnRepo.GetReturn(ctx, returnID)
	if err != nil {
		return none, err
	}
	if ret.SellerID != sellerID {
		return none, ErrUnauthorizedReturn
	}
	back, err := s.returnRepo.RecordGoodsBack(ctx, returnID, lines, s.now())
	if errors.Is(err, store.ErrReturnStatusConflict) {
		return none, ErrInvalidReturnStatus
	}
	if err != nil {
		return none, err
	}
	if back.State != orderv1.UndoStockState_UNDO_STOCK_STATE_OWED {
		return back.State, nil
	}
	call, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()
	if err := s.returnUnits(call, back.Owed); err != nil {
		s.logger.WarnContext(ctx, "units not returned to the stock yet; the sweep repeats it", "undo_id", back.Owed.UndoID, "code", status.Code(err).String())
		return back.State, nil
	}
	return orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED, nil
}

func (s *OrderService) returnUnits(ctx context.Context, owed store.OwedStock) error {
	req := &listingv1.ReturnStockRequest{ReturnKey: owed.UndoID}
	for _, item := range owed.Items {
		req.Items = append(req.Items, &listingv1.ReturnedUnits{ReservationId: item.ReservationID, Quantity: item.Quantity})
	}
	if _, err := s.domainClient.ReturnStock(ctx, req); err != nil {
		return err
	}
	mark, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()
	if err := s.returnRepo.MarkStockReturned(mark, owed.UndoID); err != nil {
		return fmt.Errorf("keep the returned stock: %w", err)
	}
	return nil
}

// SweepOwedStock repeats the calls that listing has not answered. A listing that is down ends the run.
func (s *OrderService) SweepOwedStock(ctx context.Context, _ time.Time) error {
	s.owedMuStock.Lock()
	defer s.owedMuStock.Unlock()
	page, err := s.returnRepo.ListStockOwed(ctx, s.owedStock, lifecycleBatch)
	if err == nil && len(page) == 0 && s.owedStock != "" {
		s.owedStock = ""
		page, err = s.returnRepo.ListStockOwed(ctx, "", lifecycleBatch)
	}
	if err != nil {
		return fmt.Errorf("find returns owing stock: %w", err)
	}
	for _, owed := range page {
		if ctx.Err() != nil {
			return nil
		}
		call, cancel := context.WithTimeout(ctx, s.releaseCfg.timeout)
		err := s.returnUnits(call, owed)
		cancel()
		s.owedStock = owed.UndoID
		switch code := status.Code(err); {
		case err == nil:
		case code == codes.Unavailable || code == codes.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded):
			return nil
		default:
			s.logger.ErrorContext(ctx, "the units of a return did not go back into the stock", "undo_id", owed.UndoID, "code", code.String(), "err", err)
		}
	}
	if len(page) < lifecycleBatch {
		s.owedStock = ""
	}
	return nil
}
