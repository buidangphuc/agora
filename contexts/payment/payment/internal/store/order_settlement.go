package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// OrderSettlementView is the read model of one settled order's ledger movements; every
// amount is a non-negative VND value.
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
}

func (v OrderSettlementView) Net() int64 {
	return v.Credited - v.Commission + v.CommissionReversed - v.RefundDeducted - v.PlatformVoucherClawback - v.XuClawback
}

func (s *PostgresSettlementLedger) OrderSettlement(ctx context.Context, orderID string) (OrderSettlementView, error) {
	var t PaymentTransaction
	if err := scanTransaction(s.pool.QueryRow(ctx, settledTxSQL, orderID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderSettlementView{}, ErrNotSettled
		}
		return OrderSettlementView{}, fmt.Errorf("load settled transaction: %w", err)
	}
	v := OrderSettlementView{XuCredited: t.XuAmount}
	credited := false
	rows, err := s.pool.Query(ctx, `SELECT type, seller_id, amount, COALESCE(commission_rate_bps, 0)
		FROM wallet_ledger WHERE type IN ('ORDER_SETTLEMENT', 'COMMISSION') AND reference_id = $1`, t.ID)
	if err != nil {
		return OrderSettlementView{}, fmt.Errorf("load settlement entries: %w", err)
	}
	for rows.Next() {
		var typ, seller string
		var amount int64
		var bps int32
		if err := rows.Scan(&typ, &seller, &amount, &bps); err != nil {
			rows.Close()
			return OrderSettlementView{}, fmt.Errorf("scan settlement entry: %w", err)
		}
		if typ == LedgerTypeOrderSettlement {
			v.SellerID, v.Credited, credited = seller, amount, true
		} else {
			v.Commission, v.CommissionRateBps = -amount, bps
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return OrderSettlementView{}, fmt.Errorf("read settlement entries: %w", err)
	}
	if !credited {
		return OrderSettlementView{}, ErrNotSettled
	}
	rows, err = s.pool.Query(ctx, `SELECT d.type, COALESCE(SUM(d.amount), 0)::BIGINT FROM wallet_ledger d
		JOIN payment_refunds r ON r.id = d.reference_id
		WHERE r.payment_id = $1 AND d.type IN ('REFUND_DEDUCTION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK') GROUP BY d.type`, t.ID)
	if err != nil {
		return OrderSettlementView{}, fmt.Errorf("sum refund entries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var sum int64
		if err := rows.Scan(&typ, &sum); err != nil {
			return OrderSettlementView{}, fmt.Errorf("scan refund sum: %w", err)
		}
		switch typ {
		case LedgerTypeCommissionReversal:
			v.CommissionReversed = sum
		case LedgerTypePlatformVoucherClawback:
			v.PlatformVoucherClawback = -sum
		case LedgerTypeXuClawback:
			v.XuClawback = -sum
		default:
			v.RefundDeducted = -sum
		}
	}
	return v, rows.Err()
}
