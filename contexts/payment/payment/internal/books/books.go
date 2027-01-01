// Package books keeps the balanced ledger of payment: batches of entries that sum to 0.
package books

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

type Account string

const (
	Seller       Account = "seller"
	BuyerMoney   Account = "buyer_money"
	Bank         Account = "bank"
	Commission   Account = "commission"
	XuCost       Account = "xu_cost"
	VoucherCost  Account = "voucher_cost"
	Fee          Account = "fee"
	Compensation Account = "compensation"
	Adjustment   Account = "adjustment"
)

type Kind string

const (
	KindSale             Kind = "sale"
	KindCodSale          Kind = "cod_sale"
	KindUndo             Kind = "undo"
	KindCodUndo          Kind = "cod_undo"
	KindCompensation     Kind = "compensation"
	KindCompensationCash Kind = "compensation_cash"
	KindCompensationBack Kind = "compensation_back"
	KindPayout           Kind = "payout"
	KindPayoutBack       Kind = "payout_back"
	KindFee              Kind = "fee"
	KindPayoutUnclaimed  Kind = "payout_unclaimed"
	KindAdjustment       Kind = "adjustment"
	KindRepayment        Kind = "repayment"
	KindWriteOff         Kind = "write_off"
)

type Line struct {
	Account Account
	Amount  int64
}

type Batch struct {
	ID                             string
	Kind                           Kind
	SellerID, OrderID, ReferenceID string
	RateBps                        int32
	Lines                          []Line
}

var (
	ErrUnbalanced    = errors.New("books: a batch does not balance")
	ErrBatchConflict = errors.New("books: the key of the batch is used with other content")
)

// Check refuses lines of 0, two lines of one account and a sum other than 0.
func (b Batch) Check() error {
	var sum int64
	seen := map[Account]bool{}
	for _, l := range b.Lines {
		if l.Amount == 0 || seen[l.Account] {
			return fmt.Errorf("%w: batch %s", ErrUnbalanced, b.ID)
		}
		seen[l.Account] = true
		sum += l.Amount
	}
	if sum != 0 {
		return fmt.Errorf("%w: batch %s sums to %d", ErrUnbalanced, b.ID, sum)
	}
	return nil
}

// SameContent compares the seller, the order, the reference and the lines of two batches.
func (b Batch) SameContent(other Batch) bool {
	sorted := func(lines []Line) []Line {
		return slices.SortedFunc(slices.Values(lines), func(x, y Line) int { return cmp.Compare(x.Account, y.Account) })
	}
	return b.SellerID == other.SellerID && b.OrderID == other.OrderID && b.ReferenceID == other.ReferenceID &&
		slices.Equal(sorted(b.Lines), sorted(other.Lines))
}

// Write stores b once. A batch with the same id and the same content is left alone (false); other content is ErrBatchConflict.
// A batch without lines is not written.
func Write(ctx context.Context, tx pgx.Tx, b Batch) (created bool, err error) {
	if len(b.Lines) == 0 {
		return false, nil
	}
	if err := b.Check(); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id, commission_rate_bps)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (batch_id) DO NOTHING`,
		b.ID, string(b.Kind), b.SellerID, b.OrderID, b.ReferenceID, b.RateBps)
	if err != nil {
		return false, fmt.Errorf("insert batch %s: %w", b.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, compareStored(ctx, tx, b)
	}
	accounts, owners, amounts := make([]string, len(b.Lines)), make([]string, len(b.Lines)), make([]int64, len(b.Lines))
	for i, l := range b.Lines {
		accounts[i], amounts[i] = string(l.Account), l.Amount
		if l.Account == Seller {
			owners[i] = b.SellerID
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
		SELECT $1, l.account, l.owner_id, $2, l.amount FROM unnest($3::text[], $4::text[], $5::bigint[]) AS l (account, owner_id, amount)`,
		b.ID, b.OrderID, accounts, owners, amounts); err != nil {
		return false, fmt.Errorf("insert the entries of batch %s: %w", b.ID, err)
	}
	return true, nil
}

func compareStored(ctx context.Context, tx pgx.Tx, b Batch) error {
	rows, err := tx.Query(ctx, `SELECT b.seller_id, b.order_id, b.reference_id, e.account, e.amount
		FROM ledger_batches b JOIN ledger_entries e USING (batch_id) WHERE b.batch_id = $1`, b.ID)
	if err != nil {
		return fmt.Errorf("read batch %s: %w", b.ID, err)
	}
	defer rows.Close()
	var stored Batch
	for rows.Next() {
		var account string
		var amount int64
		if err := rows.Scan(&stored.SellerID, &stored.OrderID, &stored.ReferenceID, &account, &amount); err != nil {
			return fmt.Errorf("read batch %s: %w", b.ID, err)
		}
		stored.Lines = append(stored.Lines, Line{Account: Account(account), Amount: amount})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read batch %s: %w", b.ID, err)
	}
	if !stored.SameContent(b) {
		return fmt.Errorf("%w: %s", ErrBatchConflict, b.ID)
	}
	return nil
}
