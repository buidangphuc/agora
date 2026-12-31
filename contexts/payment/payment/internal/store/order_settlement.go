package store

import (
	"context"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

// OrderSettlementView is the read model of one settled order's ledger movements; every
// amount but Compensation is a non-negative VND value.
type OrderSettlementView struct {
	SellerID           string
	Credited           int64
	Commission         int64
	CommissionRateBps  int32
	CommissionReversed int64
	RefundDeducted     int64

	PlatformVoucherClawback int64

	XuCredited int64
	XuClawback int64

	Compensation int64
}

func (v OrderSettlementView) Net() int64 {
	return v.Credited - v.Commission + v.CommissionReversed - v.RefundDeducted - v.PlatformVoucherClawback - v.XuClawback + v.Compensation
}

// SettlementOf is the view of the batches of one order, ErrNotSettled without the sale of an online order.
func SettlementOf(batches []books.Batch) (OrderSettlementView, error) {
	var v OrderSettlementView
	sold := false
	for _, b := range batches {
		if b.Kind == books.KindSale {
			v.SellerID, v.CommissionRateBps, sold = b.SellerID, b.RateBps, true
		}
		for _, l := range b.Lines {
			switch {
			case l.Account == books.Compensation:
				v.Compensation -= l.Amount
			case b.Kind == books.KindSale && l.Account == books.Commission:
				v.Commission += l.Amount
			case b.Kind == books.KindSale && l.Account != books.Seller:
				v.Credited -= l.Amount
				if l.Account == books.XuCost {
					v.XuCredited -= l.Amount
				}
			case b.Kind == books.KindUndo && l.Account == books.Commission:
				v.CommissionReversed -= l.Amount
			case b.Kind == books.KindUndo && l.Account == books.BuyerMoney:
				v.RefundDeducted += l.Amount
			case b.Kind == books.KindUndo && l.Account == books.XuCost:
				v.XuClawback += l.Amount
			case b.Kind == books.KindUndo && l.Account == books.VoucherCost:
				v.PlatformVoucherClawback += l.Amount
			}
		}
	}
	if !sold {
		return OrderSettlementView{}, ErrNotSettled
	}
	return v, nil
}

func (s *PostgresSettlementLedger) OrderSettlement(ctx context.Context, orderID string) (OrderSettlementView, error) {
	batches, err := batchesWhere(ctx, s.pool, `b.order_id = $1`, orderID)
	if err != nil {
		return OrderSettlementView{}, err
	}
	return SettlementOf(batches)
}
