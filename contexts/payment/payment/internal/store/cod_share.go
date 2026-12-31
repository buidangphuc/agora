package store

import (
	"context"
	"time"
)

const (
	LedgerTypeCodPlatformShare = "COD_PLATFORM_SHARE"
	LedgerTypeCodShareReversal = "COD_SHARE_REVERSAL"
)

type CodSale struct {
	OrderID  string
	SellerID string
	Cash     int64
	Xu       int64
	Voucher  int64
}

func (s *PostgresSettlementLedger) CreditCodShare(ctx context.Context, sale CodSale) error {
	return s.inUndoTx(ctx, func(tx UndoTx) error { return CreditCashIn(tx, sale, time.Now().UTC()) })
}
