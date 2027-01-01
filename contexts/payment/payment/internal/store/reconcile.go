package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// ReconcileBooks reads the books of payment for the nightly comparison.
type ReconcileBooks struct {
	pool *pgxpool.Pool
}

func NewReconcileBooks(pool *pgxpool.Pool) *ReconcileBooks {
	return &ReconcileBooks{pool: pool}
}

// SettledPayment is a paid payment with what was refunded of it.
type SettledPayment struct {
	ID         string
	OrderID    string
	Amount     int64
	XuAmount   int64
	Refunded   int64
	RefundedXu int64
	Status     PaymentStatus
}

// SettledPosition is a settled payment in the order of its last update.
type SettledPosition struct {
	PaymentID string
	OrderID   string
	UpdatedAt time.Time
}

// BookError is a record of payment whose own parts disagree.
type BookError struct {
	ID     string
	Ours   string
	Theirs string
}

// CashSale is the cod_sales row of an order that was not paid online.
type CashSale struct {
	OrderID  string
	SellerID string
	Cash     int64
	Xu       int64
	Voucher  int64
}

const (
	UndoBooked            = "booked"
	UndoChannelSellerCash = "seller_cash"

	TransferStateNone          = ""
	TransferStateNothingToSend = "nothing_to_send"
	TransferStateNotCollected  = "not_collected"
	TransferStateOnTheWay      = "on_the_way"
	TransferStatePaid          = "paid"
	TransferStateStuck         = "stuck"
	TransferStatePaidByHand    = "paid_by_hand"
)

var (
	undoKindWords = map[string]orderv1.UndoKind{
		"cancel": orderv1.UndoKind_UNDO_KIND_CANCEL, "return": orderv1.UndoKind_UNDO_KIND_RETURN,
		"goodwill": orderv1.UndoKind_UNDO_KIND_GOODWILL,
	}
	undoChannelWords = map[string]orderv1.UndoChannel{
		"provider": orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, UndoChannelSellerCash: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH,
		"none": orderv1.UndoChannel_UNDO_CHANNEL_NONE,
	}
	undoBearerWords = map[string]orderv1.UndoBearer{
		"seller": orderv1.UndoBearer_UNDO_BEARER_SELLER, "agora": orderv1.UndoBearer_UNDO_BEARER_AGORA,
	}
)

// ReconciledTransfer is the provider refund of an undo.
type ReconciledTransfer struct {
	Amount int64
	State  string
}

// ReconciledUndo is a row of payment_undos with its transfer.
type ReconciledUndo struct {
	books.Undo
	Seq           int32
	State         string
	Code          string
	PaymentID     string
	TransferState string
	LateMoney     int64
	Version       int32
	Transfer      *ReconciledTransfer
	CashDebt      int64
}

// OrderBooks is what payment has booked for a set of orders, by order id.
type OrderBooks struct {
	Payments  map[string]SettledPayment
	CashSales map[string]CashSale
	Undos     map[string][]ReconciledUndo
	Batches   map[string][]books.Batch
	Released  map[string]bool
}

var settledStatuses = []int32{int32(PaymentStatusPaid), int32(PaymentStatusRefunded), int32(PaymentStatusPartiallyRefunded)}

func collect[T any](ctx context.Context, q DBTX, what, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	return out, nil
}

func (b *ReconcileBooks) atOneMoment(ctx context.Context, read func(pgx.Tx) error) error {
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("begin the read of the books: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return read(tx)
}

// SettledUpdated returns the settled payments updated in [from, to) after the
// given one.
func (b *ReconcileBooks) SettledUpdated(ctx context.Context, from, to time.Time, after SettledPosition, limit int) ([]SettledPosition, error) {
	return collect[SettledPosition](ctx, b.pool, "settled payments", `SELECT id, order_id, updated_at FROM payment_transactions
		WHERE status = ANY($1) AND updated_at >= $2 AND updated_at < $3 AND (updated_at, order_id, id) > ($4, $5, $6)
		ORDER BY updated_at, order_id, id LIMIT $7`, settledStatuses, from, to, after.UpdatedAt, after.OrderID, after.PaymentID, limit)
}

// UndoneOrders returns the ids, after the given one, of the orders with an undo updated in [from, to).
func (b *ReconcileBooks) UndoneOrders(ctx context.Context, from, to time.Time, after string, limit int) ([]string, error) {
	rows, err := b.pool.Query(ctx, `SELECT DISTINCT order_id FROM payment_undos
		WHERE updated_at >= $1 AND updated_at < $2 AND order_id > $3 ORDER BY order_id LIMIT $4`, from, to, after, limit)
	if err != nil {
		return nil, fmt.Errorf("read undone orders: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read undone orders: %w", err)
	}
	return ids, nil
}

// OfOrders reads the books of the named orders as they are at one moment.
func (b *ReconcileBooks) OfOrders(ctx context.Context, orderIDs []string) (OrderBooks, error) {
	var out OrderBooks
	err := b.atOneMoment(ctx, func(tx pgx.Tx) error {
		var err error
		if out.Payments, err = settledPaymentsOf(ctx, tx, orderIDs); err != nil {
			return err
		}
		if out.CashSales, err = cashSalesOf(ctx, tx, orderIDs); err != nil {
			return err
		}
		if out.Undos, err = undosOf(ctx, tx, orderIDs); err != nil {
			return err
		}
		batches, err := batchesWhere(ctx, tx, `b.order_id = ANY($1)`, orderIDs)
		if err != nil {
			return err
		}
		out.Batches = map[string][]books.Batch{}
		for _, batch := range batches {
			out.Batches[batch.OrderID] = append(out.Batches[batch.OrderID], batch)
		}
		out.Released, err = releasedOf(ctx, tx, orderIDs)
		return err
	})
	return out, err
}

func settledPaymentsOf(ctx context.Context, q DBTX, orderIDs []string) (map[string]SettledPayment, error) {
	list, err := collect[SettledPayment](ctx, q, "settled payments", `SELECT id, order_id, amount, xu_amount, refunded_amount, refunded_xu, status
		FROM payment_transactions WHERE order_id = ANY($1) AND status = ANY($2)`, orderIDs, settledStatuses)
	if err != nil {
		return nil, err
	}
	out := make(map[string]SettledPayment, len(list))
	for _, p := range list {
		out[p.OrderID] = p
	}
	return out, nil
}

func cashSalesOf(ctx context.Context, q DBTX, orderIDs []string) (map[string]CashSale, error) {
	list, err := collect[CashSale](ctx, q, "cash sales", `SELECT order_id, seller_id, cash_amount, xu_amount, voucher_amount
		FROM cod_sales WHERE order_id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]CashSale, len(list))
	for _, s := range list {
		out[s.OrderID] = s
	}
	return out, nil
}

func undosOf(ctx context.Context, q DBTX, orderIDs []string) (map[string][]ReconciledUndo, error) {
	rows, err := q.Query(ctx, `SELECT u.undo_id, u.order_id, u.seller_id, u.kind, u.channel, u.borne_by, u.before_value, u.order_value,
			u.goods_value, u.shipping_value, u.money, u.xu, u.platform_voucher, u.platform_voucher_goods, u.goods_paid, u.goods_undone,
			u.all_goods_undone, u.seq, u.state, u.code, COALESCE(u.payment_id, ''), u.transfer_state, u.late_money, u.version,
			p.amount, p.status, p.paid_by_hand, COALESCE(d.amount, 0)
		FROM payment_undos u LEFT JOIN provider_refunds p ON p.id = u.transfer_id
			LEFT JOIN cash_debts d ON d.undo_id = u.undo_id AND d.closed_at IS NULL
		WHERE u.order_id = ANY($1) ORDER BY u.order_id, u.seq, u.undo_id`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}
	defer rows.Close()
	out := map[string][]ReconciledUndo{}
	for rows.Next() {
		var u ReconciledUndo
		var kind, channel, bearer string
		var amount *int64
		var status *string
		var byHand *bool
		if err := rows.Scan(&u.ID, &u.OrderID, &u.SellerID, &kind, &channel, &bearer, &u.Before, &u.OrderValue,
			&u.Goods, &u.Shipping, &u.Money, &u.Xu, &u.Voucher, &u.VoucherGoods, &u.GoodsPaid, &u.GoodsUndone,
			&u.AllGoodsUndone, &u.Seq, &u.State, &u.Code, &u.PaymentID, &u.TransferState, &u.LateMoney, &u.Version,
			&amount, &status, &byHand, &u.CashDebt); err != nil {
			return nil, fmt.Errorf("read undos: %w", err)
		}
		u.Kind, u.Channel, u.BorneBy = undoKindWords[kind], undoChannelWords[channel], undoBearerWords[bearer]
		if amount != nil {
			u.Transfer = &ReconciledTransfer{Amount: *amount, State: transferStateOf(parseWord[ProviderRefundStatus](*status), *byHand)}
		}
		out[u.OrderID] = append(out[u.OrderID], u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}
	return out, nil
}

func transferStateOf(status ProviderRefundStatus, byHand bool) string {
	switch status {
	case ProviderRefundSucceeded:
		if byHand {
			return TransferStatePaidByHand
		}
		return TransferStatePaid
	case ProviderRefundFailed:
		return TransferStateStuck
	default:
		return TransferStateOnTheWay
	}
}

func batchesWhere(ctx context.Context, q DBTX, where string, args ...any) ([]books.Batch, error) {
	rows, err := q.Query(ctx, `SELECT b.batch_id, b.kind, b.seller_id, b.order_id, b.reference_id, b.commission_rate_bps, e.account, e.amount
		FROM ledger_batches b LEFT JOIN ledger_entries e USING (batch_id) WHERE `+where+` ORDER BY b.batch_id, e.account`, args...)
	if err != nil {
		return nil, fmt.Errorf("read batches: %w", err)
	}
	defer rows.Close()
	var out []books.Batch
	for rows.Next() {
		var b books.Batch
		var account *string
		var amount *int64
		if err := rows.Scan(&b.ID, &b.Kind, &b.SellerID, &b.OrderID, &b.ReferenceID, &b.RateBps, &account, &amount); err != nil {
			return nil, fmt.Errorf("read batches: %w", err)
		}
		if len(out) == 0 || out[len(out)-1].ID != b.ID {
			out = append(out, b)
		}
		if account != nil {
			out[len(out)-1].Lines = append(out[len(out)-1].Lines, books.Line{Account: books.Account(*account), Amount: *amount})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read batches: %w", err)
	}
	return out, nil
}

func releasedOf(ctx context.Context, q DBTX, orderIDs []string) (map[string]bool, error) {
	rows, err := q.Query(ctx, `SELECT order_id FROM released_orders WHERE order_id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("read released orders: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read released orders: %w", err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// BatchErrors returns the batches written in [from, to), and the named ones, that have no entry or do not sum to 0.
func (b *ReconcileBooks) BatchErrors(ctx context.Context, from, to time.Time, batchIDs []string) ([]BookError, error) {
	return collect[BookError](ctx, b.pool, "ledger batches", `SELECT b.batch_id,
			COUNT(e.batch_id) || ' entries that sum to ' || COALESCE(SUM(e.amount), 0), 'entries that sum to 0'
		FROM ledger_batches b LEFT JOIN ledger_entries e USING (batch_id)
		WHERE (b.created_at >= $1 AND b.created_at < $2) OR b.batch_id = ANY($3)
		GROUP BY b.batch_id HAVING COUNT(e.batch_id) = 0 OR SUM(e.amount) <> 0 ORDER BY b.batch_id`, from, to, batchIDs)
}

type payoutRow struct {
	ID           string
	SellerID     string
	Amount       int64
	Status       PayoutStatus
	TransferCode string
	Unclaimed    bool
}

// PayoutErrors checks the payouts changed in [from, to) and the
// named ones against their batches.
func (b *ReconcileBooks) PayoutErrors(ctx context.Context, from, to time.Time, payoutIDs []string) ([]BookError, error) {
	var out []BookError
	err := b.atOneMoment(ctx, func(tx pgx.Tx) error {
		payouts, err := collect[payoutRow](ctx, tx, "payouts", `SELECT id, seller_id, amount, status, transfer_code, unclaimed FROM payout_requests
			WHERE (updated_at >= $1 AND updated_at < $2) OR id = ANY($3)
			ORDER BY id`, from, to, payoutIDs)
		if err != nil {
			return err
		}
		ids := make([]string, 0, 2*len(payouts))
		for _, p := range payouts {
			ids = append(ids, books.PayoutBatch(p.ID, p.SellerID, p.Amount).ID, books.PayoutBackBatch(p.ID, p.SellerID, p.Amount).ID)
		}
		batches, err := batchesWhere(ctx, tx, `b.batch_id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		stored := make(map[string]books.Batch, len(batches))
		for _, batch := range batches {
			stored[batch.ID] = batch
		}
		for _, p := range payouts {
			out = append(out, p.check(stored)...)
		}
		return nil
	})
	return out, err
}

func cameBack(status PayoutStatus) bool {
	return status == PayoutStatusRejected || status == PayoutStatusFailed
}

func (p payoutRow) check(stored map[string]books.Batch) []BookError {
	var ours, theirs []string
	wrong := func(want, got string) {
		ours, theirs = append(ours, want), append(theirs, got)
	}
	debit := books.PayoutBatch(p.ID, p.SellerID, p.Amount)
	if got, found := stored[debit.ID]; !found || !got.SameContent(debit) {
		wrong(fmt.Sprintf("payout of %d", p.Amount), p.describe(got, found, "batch", "no batch"))
	}
	if p.Status == PayoutStatusCompleted && p.TransferCode == "" {
		wrong("a transfer code", "none")
	}
	back, owed := books.PayoutBackBatch(p.ID, p.SellerID, p.Amount), "back to the seller"
	if p.Unclaimed {
		back, owed = books.PayoutUnclaimedBatch(p.ID, p.SellerID, p.Amount), "back to Agora"
	}
	got, found := stored[back.ID]
	switch isBack := cameBack(p.Status); {
	case isBack && (!found || got.Kind != back.Kind || !got.SameContent(back)):
		wrong(fmt.Sprintf("%s: %d", owed, p.Amount), p.describe(got, found, string(got.Kind), "nothing came back"))
	case !isBack && found:
		wrong("nothing came back", p.describe(got, found, string(got.Kind), ""))
	}
	if len(ours) == 0 {
		return nil
	}
	return []BookError{{ID: p.ID, Ours: strings.Join(ours, "; "), Theirs: strings.Join(theirs, "; ")}}
}

func (p payoutRow) describe(got books.Batch, found bool, what, missing string) string {
	switch {
	case !found:
		return missing
	case got.SellerID != p.SellerID:
		return fmt.Sprintf("batch of another seller: %v", got.Lines)
	}
	return fmt.Sprintf("%s of %v", what, got.Lines)
}
