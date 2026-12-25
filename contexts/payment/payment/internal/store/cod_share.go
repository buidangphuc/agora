package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const (
	LedgerTypeCodPlatformShare = "COD_PLATFORM_SHARE"
	LedgerTypeCodShareReversal = "COD_SHARE_REVERSAL"
)

type CodShare struct {
	OrderID  string
	SellerID string
	Xu       int64
	Voucher  int64
}

type CodShareReversal struct {
	ReturnID string
	CodShare
}

func (s CodShare) Entry() LedgerEntry {
	return LedgerEntry{SellerID: s.SellerID, Type: LedgerTypeCodPlatformShare, Amount: s.Xu + s.Voucher, Status: LedgerStatusCompleted, ReferenceID: s.OrderID}
}

func (r CodShareReversal) Entry() LedgerEntry {
	return LedgerEntry{SellerID: r.SellerID, Type: LedgerTypeCodShareReversal, Amount: -(r.Xu + r.Voucher), Status: LedgerStatusCompleted, ReferenceID: r.ReturnID}
}

func (s *PostgresSettlementLedger) CreditCodShare(ctx context.Context, share CodShare) error {
	return s.withSeller(ctx, share.SellerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO cod_shares (order_id, seller_id, xu_amount, voucher_amount)
			VALUES ($1, $2, $3, $4) ON CONFLICT (order_id) DO NOTHING`, share.OrderID, share.SellerID, share.Xu, share.Voucher); err != nil {
			return fmt.Errorf("store cod share: %w", err)
		}
		if _, _, err := insertLedgerOnce(ctx, tx, share.Entry()); err != nil {
			return err
		}
		reversals, err := codReversalsOf(ctx, tx, share.OrderID)
		if err != nil {
			return err
		}
		for _, r := range reversals {
			if _, _, err := insertLedgerOnce(ctx, tx, r.Entry()); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *PostgresSettlementLedger) ReverseCodShare(ctx context.Context, reversal CodShareReversal) error {
	return s.withSeller(ctx, reversal.SellerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO cod_share_reversals (return_id, order_id, seller_id, xu_amount, voucher_amount)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (return_id) DO NOTHING`, reversal.ReturnID, reversal.OrderID, reversal.SellerID, reversal.Xu, reversal.Voucher)
		if err != nil {
			return fmt.Errorf("store cod share reversal: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if _, err := entryByReference(ctx, tx, LedgerTypeCodPlatformShare, reversal.OrderID); errors.Is(err, ErrLedgerEntryNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		_, _, err = insertLedgerOnce(ctx, tx, reversal.Entry())
		return err
	})
}

func (s *PostgresSettlementLedger) withSeller(ctx context.Context, sellerID string, run func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockSeller(ctx, tx, sellerID); err != nil {
			return err
		}
		return run(tx)
	})
}

func codReversalsOf(ctx context.Context, tx pgx.Tx, orderID string) ([]CodShareReversal, error) {
	rows, err := tx.Query(ctx, `SELECT return_id, order_id, seller_id, xu_amount, voucher_amount FROM cod_share_reversals
		WHERE order_id = $1 ORDER BY created_at, return_id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list cod share reversals: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CodShareReversal, error) {
		var r CodShareReversal
		err := row.Scan(&r.ReturnID, &r.OrderID, &r.SellerID, &r.Xu, &r.Voucher)
		return r, err
	})
}
