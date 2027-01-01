package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type SellerMoneyRows struct {
	Payout    func(PayoutRequest) (outbox.Row, error)
	Balance   func(BalanceChange) (outbox.Row, error)
	Unmatched func(UnmatchedChange) (outbox.Row, error)
}

type BalanceChange struct {
	ID, SellerID string
	Change       paymentv1.SellerBalanceChange
	Amount       int64
	OrderID      string
	DebtCause    paymentv1.SellerDebtCause
	Reason       paymentv1.AdjustmentReason
	At           time.Time
}

type UnmatchedChange struct {
	ID, BuyerID, OrderID string
	Amount               int64
	Reason               UnmatchedReason
	State                paymentv1.UndoTransferState
	Method               PaymentMethod
	Version              int32
	At                   time.Time
}

type SellerMoney struct {
	outbox *outbox.Store
	rows   SellerMoneyRows
}

func NewSellerMoney(ob *outbox.Store, rows SellerMoneyRows) *SellerMoney {
	return &SellerMoney{outbox: ob, rows: rows}
}

func (m *SellerMoney) TellPayout(ctx context.Context, tx pgx.Tx, p PayoutRequest) error {
	return tell(ctx, tx, m.outbox, p.SellerID, p, m.rows.Payout)
}

func (m *SellerMoney) TellUnmatched(ctx context.Context, tx pgx.Tx, c UnmatchedChange) error {
	return tell(ctx, tx, m.outbox, c.BuyerID, c, m.rows.Unmatched)
}

func (m *SellerMoney) TellBalance(ctx context.Context, tx pgx.Tx, c BalanceChange) error {
	return tell(ctx, tx, m.outbox, c.SellerID, c, m.rows.Balance)
}

func tell[C any](ctx context.Context, tx pgx.Tx, ob *outbox.Store, reader string, change C, build func(C) (outbox.Row, error)) error {
	erased, err := AccountErased(ctx, tx, reader)
	if err != nil || erased {
		return err
	}
	row, err := build(change)
	if err != nil {
		return err
	}
	return ob.EnqueueTx(ctx, tx, row)
}

func AccountErased(ctx context.Context, q DBTX, userID string) (bool, error) {
	var erased bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erased_accounts WHERE user_id = $1)`, userID).Scan(&erased); err != nil {
		return false, fmt.Errorf("read erased account: %w", err)
	}
	return erased, nil
}
