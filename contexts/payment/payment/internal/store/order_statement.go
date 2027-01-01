package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var ErrNoStatement = errors.New("payment has nothing about this order for this reader")

type BookedBatch struct {
	books.Batch
	At time.Time
}

// StatementUndo is an undo that names a seller; GivenBack is its money when it is booked and its cash is done.
type StatementUndo struct {
	SellerID  string
	GivenBack int64
}

// StatementRecord is what the tables hold about one order, for all its sellers: batches by time then id, undos by seq then id.
type StatementRecord struct {
	OrderID    string
	Batches    []BookedBatch
	CashSale   *CodSale
	ReleasedTo string
	ReleasedAt *time.Time
	Undos      []StatementUndo
}

// StatementReader is who asks; Staff holds payment.view.
type StatementReader struct {
	UserID string
	Staff  bool
}

type StatementTotal struct {
	Type   paymentv1.WalletTransactionType
	Amount int64
}

type StatementCash struct{ Received, GivenBack int64 }

type OrderStatement struct {
	OrderID, SellerID string
	Entries           []LedgerEntry
	Totals            []StatementTotal
	Net               int64
	CommissionRateBps int32
	XuCredited        int64
	ReleasedAt        *time.Time
	Cash              *StatementCash
	OtherSellerIDs    []string
}

// StatementFor picks the seller whose statement the reader may see and builds it from the rows that name this seller.
func StatementFor(r StatementRecord, reader StatementReader) (OrderStatement, error) {
	sellerID := statementSeller(r, reader)
	if sellerID == "" {
		return OrderStatement{}, ErrNoStatement
	}
	out := OrderStatement{OrderID: r.OrderID, SellerID: sellerID, ReleasedAt: r.ReleasedAt}
	total := map[paymentv1.WalletTransactionType]int{}
	for _, b := range r.Batches {
		if b.SellerID != sellerID {
			if reader.Staff && !slices.Contains(out.OtherSellerIDs, b.SellerID) {
				out.OtherSellerIDs = append(out.OtherSellerIDs, b.SellerID)
			}
			continue
		}
		entries, err := statementEntries(r.OrderID, b)
		if err != nil {
			return OrderStatement{}, err
		}
		for _, e := range entries {
			i, ok := total[e.typ]
			if !ok {
				i = len(out.Totals)
				total[e.typ] = i
				out.Totals = append(out.Totals, StatementTotal{Type: e.typ})
			}
			out.Totals[i].Amount += e.Amount
			out.Net += e.Amount
			out.Entries = append(out.Entries, e.LedgerEntry)
		}
		if b.Kind == books.KindSale {
			out.CommissionRateBps = b.RateBps
		}
		if b.Kind == books.KindSale || b.Kind == books.KindCodSale {
			for _, l := range b.Lines {
				if l.Account == books.XuCost {
					out.XuCredited = -l.Amount
				}
			}
		}
	}
	if r.CashSale != nil && r.CashSale.SellerID == sellerID {
		out.Cash = &StatementCash{Received: r.CashSale.Cash}
		for _, u := range r.Undos {
			if u.SellerID == sellerID {
				out.Cash.GivenBack += u.GivenBack
			}
		}
	}
	return out, nil
}

func statementSeller(r StatementRecord, reader StatementReader) string {
	var named []string
	if r.CashSale != nil {
		named = append(named, r.CashSale.SellerID)
	}
	if r.ReleasedAt != nil {
		named = append(named, r.ReleasedTo)
	}
	for _, b := range r.Batches {
		named = append(named, b.SellerID)
	}
	for _, u := range r.Undos {
		named = append(named, u.SellerID)
	}
	switch {
	case reader.UserID != "" && slices.Contains(named, reader.UserID):
		return reader.UserID
	case reader.Staff && len(named) > 0:
		return named[0]
	default:
		return ""
	}
}

type statementEntry struct {
	LedgerEntry
	typ paymentv1.WalletTransactionType
}

func statementEntries(orderID string, b BookedBatch) ([]statementEntry, error) {
	amounts := map[paymentv1.WalletTransactionType]int64{}
	var batchAmount int64
	for _, l := range b.Lines {
		if l.Account == books.Seller {
			continue
		}
		typ, ok := LineOf(b.Kind, l.Account)
		if !ok {
			return nil, fmt.Errorf("batch %s of kind %s has no wallet line for the account %s", b.ID, b.Kind, strings.ToLower(string(l.Account)))
		}
		amounts[typ] -= l.Amount
		batchAmount -= l.Amount
	}
	out := make([]statementEntry, 0, len(amounts))
	for typ, amount := range amounts {
		out = append(out, statementEntry{NewWalletEntry(b.SellerID, b.ID, orderID, b.ReferenceID, typ, amount, batchAmount, 0, b.At), typ})
	}
	slices.SortFunc(out, func(a, b statementEntry) int { return cmp.Compare(a.typ, b.typ) })
	return out, nil
}

const statementBatchesSQL = `SELECT b.batch_id, b.kind, b.seller_id, b.order_id, b.reference_id, b.commission_rate_bps, b.created_at,
		e.account, e.amount
	FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
	WHERE b.order_id = $1 AND b.order_id <> '' ORDER BY b.created_at, b.batch_id, e.account`

const statementFactsSQL = `SELECT c.seller_id, c.cash_amount, r.seller_id, r.released_at
	FROM (SELECT $1::text AS id) o
	LEFT JOIN cod_sales c ON c.order_id = o.id LEFT JOIN released_orders r ON r.order_id = o.id`

const statementUndosSQL = `SELECT u.seller_id, CASE WHEN u.state = $2 AND u.cash_state = $3 THEN u.money ELSE 0 END
	FROM payment_undos u WHERE u.order_id = $1 AND u.seller_id <> '' ORDER BY u.seq, u.undo_id`

func readStatement(ctx context.Context, tx pgx.Tx, orderID string) (StatementRecord, error) {
	r := StatementRecord{OrderID: orderID}
	rows, err := tx.Query(ctx, statementBatchesSQL, orderID)
	if err != nil {
		return r, fmt.Errorf("read the batches: %w", err)
	}
	var b BookedBatch
	var account string
	var amount int64
	if _, err := pgx.ForEachRow(rows, []any{&b.ID, &b.Kind, &b.SellerID, &b.OrderID, &b.ReferenceID, &b.RateBps, &b.At, &account, &amount},
		func() error {
			if n := len(r.Batches); n == 0 || r.Batches[n-1].ID != b.ID {
				r.Batches = append(r.Batches, b)
			}
			last := &r.Batches[len(r.Batches)-1]
			last.Lines = append(last.Lines, books.Line{Account: books.Account(account), Amount: amount})
			return nil
		}); err != nil {
		return r, fmt.Errorf("read the batches: %w", err)
	}

	var cashSeller, releasedTo *string
	var cash *int64
	if err := tx.QueryRow(ctx, statementFactsSQL, orderID).Scan(&cashSeller, &cash, &releasedTo, &r.ReleasedAt); err != nil {
		return r, fmt.Errorf("read the cash sale and the release: %w", err)
	}
	if cashSeller != nil {
		r.CashSale = &CodSale{OrderID: orderID, SellerID: *cashSeller, Cash: *cash}
	}
	if releasedTo != nil {
		r.ReleasedTo = *releasedTo
	}

	rows, err = tx.Query(ctx, statementUndosSQL, orderID,
		enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED), enumtext.Of(orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE))
	if err != nil {
		return r, fmt.Errorf("read the undos: %w", err)
	}
	if r.Undos, err = pgx.CollectRows(rows, pgx.RowToStructByPos[StatementUndo]); err != nil {
		return r, fmt.Errorf("read the undos: %w", err)
	}
	return r, nil
}

// OrderStatement reads one snapshot of the books and writes nothing.
func (s *PostgresSettlementLedger) OrderStatement(ctx context.Context, orderID string, reader StatementReader) (OrderStatement, error) {
	var record StatementRecord
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		record, err = readStatement(ctx, tx, orderID)
		return err
	})
	if err != nil {
		return OrderStatement{}, fmt.Errorf("order statement: %w", err)
	}
	return StatementFor(record, reader)
}
