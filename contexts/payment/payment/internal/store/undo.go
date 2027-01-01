package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// AnswerFn builds the outbox row of one answer.
type AnswerFn func(UndoAnswer) (outbox.Row, error)

type pgUndoTx struct {
	ctx    context.Context
	tx     pgx.Tx
	outbox *outbox.Store
	answer AnswerFn
	took   []books.Batch
}

func (s *PostgresSettlementLedger) inUndoTx(ctx context.Context, run func(UndoTx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		undo := &pgUndoTx{ctx: ctx, tx: tx, outbox: s.outbox, answer: s.answer}
		if err := run(undo); err != nil {
			return err
		}
		entered, wrote, err := EnteredOf(undo.took)
		if err != nil || !wrote {
			return err
		}
		return s.money.AfterEntries(ctx, tx, entered)
	})
}

// EnteredOf is what one transaction wrote in the wallet of its one seller, false when it wrote nothing there.
func EnteredOf(took []books.Batch) (Entered, bool, error) {
	if len(took) == 0 {
		return Entered{}, false, nil
	}
	e := Entered{SellerID: took[0].SellerID, Batches: took}
	for _, b := range took {
		if b.SellerID != e.SellerID {
			return Entered{}, false, fmt.Errorf("one transaction wrote entries of two sellers, batch %s", b.ID)
		}
	}
	return e, true, nil
}

// HasSellerLine says that b moves money of its seller.
func HasSellerLine(b books.Batch) bool {
	return slices.ContainsFunc(b.Lines, func(l books.Line) bool { return l.Account == books.Seller })
}

func (s *PostgresSettlementLedger) BookUndo(ctx context.Context, in UndoAsked) (UndoAnswer, error) {
	var out UndoAnswer
	err := s.inUndoTx(ctx, func(tx UndoTx) error {
		var err error
		out, err = BookUndoIn(tx, in, time.Now().UTC())
		return err
	})
	if err != nil {
		return UndoAnswer{}, fmt.Errorf("book undo: %w", err)
	}
	return out, nil
}

func (s *PostgresSettlementLedger) MoveUndoCash(ctx context.Context, undoID string, state orderv1.UndoMoneyState) error {
	err := s.inUndoTx(ctx, func(tx UndoTx) error { return MoveCashIn(tx, undoID, state, time.Now().UTC()) })
	if err != nil {
		return fmt.Errorf("move the cash of an undo: %w", err)
	}
	return nil
}

func lockOrder(ctx context.Context, q DBTX, orderID string) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('payment_order:' || $1, 0))`, orderID); err != nil {
		return fmt.Errorf("lock order: %w", err)
	}
	return nil
}

func (p *pgUndoTx) LockOrder(orderID string) error   { return lockOrder(p.ctx, p.tx, orderID) }
func (p *pgUndoTx) LockSeller(sellerID string) error { return lockSeller(p.ctx, p.tx, sellerID) }
func (p *pgUndoTx) Write(b books.Batch) (bool, error) {
	created, err := books.Write(p.ctx, p.tx, b)
	if err == nil && created && HasSellerLine(b) {
		p.took = append(p.took, b)
	}
	return created, err
}

func (p *pgUndoTx) payment(sql string, args ...any) (PaymentTransaction, bool, error) {
	var t PaymentTransaction
	err := scanTransaction(p.tx.QueryRow(p.ctx, `SELECT `+txColumns+` FROM payment_transactions `+sql, args...), &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentTransaction{}, false, nil
	}
	if err != nil {
		return PaymentTransaction{}, false, fmt.Errorf("lock payment: %w", err)
	}
	return t, true, nil
}

func (p *pgUndoTx) LockSettledPayment(orderID string) (PaymentTransaction, bool, error) {
	return p.payment(`WHERE order_id = $1 AND status = ANY($2) ORDER BY created_at DESC, id DESC LIMIT 1 FOR UPDATE`, orderID, settledPayments)
}

func (p *pgUndoTx) LockLatestPayment(orderID string) (PaymentTransaction, bool, error) {
	return p.payment(`WHERE order_id = $1 ORDER BY (status = $2), created_at DESC LIMIT 1 FOR UPDATE`, orderID, PaymentStatusCancelled)
}

func (p *pgUndoTx) SavePayment(t PaymentTransaction) error {
	if _, err := p.tx.Exec(p.ctx, `UPDATE payment_transactions SET status = $2, refunded_amount = $3, refunded_xu = $4, updated_at = now()
		WHERE id = $1`, t.ID, t.Status, t.RefundedAmount, t.RefundedXu); err != nil {
		return fmt.Errorf("save payment: %w", err)
	}
	return nil
}

func (p *pgUndoTx) LateMoney(paymentID string) (LateTransfer, bool, error) {
	var id, status string
	var byHand bool
	var out LateTransfer
	err := p.tx.QueryRow(p.ctx, `SELECT r.id, r.amount, r.status, r.paid_by_hand FROM unmatched_money u
		JOIN provider_refunds r ON r.unmatched_id = u.id
		WHERE u.transaction_id = $1 AND u.reason = $2 ORDER BY u.created_at, u.id LIMIT 1 FOR UPDATE OF r`,
		paymentID, wordOf(UnmatchedOrderCancelled)).Scan(&id, &out.Amount, &status, &byHand)
	if errors.Is(err, pgx.ErrNoRows) {
		return LateTransfer{}, false, nil
	}
	if err != nil {
		return LateTransfer{}, false, fmt.Errorf("read late money: %w", err)
	}
	out.ID, out.State = id, TransferStateOf(parseWord[ProviderRefundStatus](status), byHand)
	return out, true, nil
}

// TransferStateOf is how an answer names the state of a provider refund.
func TransferStateOf(status ProviderRefundStatus, byHand bool) paymentv1.UndoTransferState {
	switch {
	case status == ProviderRefundFailed:
		return paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK
	case status != ProviderRefundSucceeded:
		return transferOnItsWay
	case byHand:
		return paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND
	default:
		return paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
	}
}

func (p *pgUndoTx) RequestTransfer(t PaymentTransaction, id string, amount int64) error {
	err := requestProviderRefund(p.ctx, p.tx, t.SettledProvider, t.SettledTxnID, id, nil, amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRefundAboveReceipt
	}
	return err
}

const undoColumns = `undo_id, order_id, seller_id, COALESCE(payment_id, ''), COALESCE(transfer_id, ''), return_id, seq, kind, channel, borne_by,
	before_value, asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid,
	goods_undone, all_goods_undone, state, code, transfer_state, cash_state, late_money, commission_back, seller_net, version, decided_at, updated_at`

func scanUndo(row pgx.CollectableRow) (UndoRow, error) {
	var r UndoRow
	var kind, channel, bearer, state, code, transferState, cash string
	u := &r.Undo
	if err := row.Scan(&u.ID, &u.OrderID, &u.SellerID, &r.PaymentID, &r.TransferID, &u.ReturnID, &u.Seq, &kind, &channel, &bearer,
		&u.Before, &u.Asked, &u.Goods, &u.Shipping, &u.Money, &u.Xu, &u.Voucher, &u.VoucherGoods, &u.OrderValue, &u.GoodsPaid,
		&u.GoodsUndone, &u.AllGoodsUndone, &state, &code, &transferState, &cash, &r.LateMoney, &r.CommissionBack, &r.SellerNet,
		&r.Version, &u.DecidedAt, &r.ChangedAt); err != nil {
		return UndoRow{}, err
	}
	u.Kind, _ = enumtext.Parse[orderv1.UndoKind](kind)
	u.Channel, _ = enumtext.Parse[orderv1.UndoChannel](channel)
	u.BorneBy, _ = enumtext.Parse[orderv1.UndoBearer](bearer)
	r.State, _ = enumtext.Parse[paymentv1.UndoBookingState](state)
	r.Code, _ = enumtext.Parse[paymentv1.UndoRefusal](code)
	r.Transfer, _ = enumtext.Parse[paymentv1.UndoTransferState](transferState)
	r.CashState, _ = enumtext.Parse[orderv1.UndoMoneyState](cash)
	return r, nil
}

func (p *pgUndoTx) undos(sql string, arg string) ([]UndoRow, error) {
	rows, err := p.tx.Query(p.ctx, `SELECT `+undoColumns+` FROM payment_undos `+sql, arg)
	if err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanUndo)
	if err != nil {
		return nil, fmt.Errorf("read undos: %w", err)
	}
	return out, nil
}

func (p *pgUndoTx) UndoRow(undoID string) (UndoRow, bool, error) {
	out, err := p.undos(`WHERE undo_id = $1`, undoID)
	if err != nil || len(out) == 0 {
		return UndoRow{}, false, err
	}
	return out[0], true, nil
}

func (p *pgUndoTx) LockUndoRow(undoID string) (UndoRow, bool, error) {
	out, err := p.undos(`WHERE undo_id = $1 FOR UPDATE`, undoID)
	if err != nil || len(out) == 0 {
		return UndoRow{}, false, err
	}
	return out[0], true, nil
}

func (p *pgUndoTx) OrderUndos(orderID string) ([]UndoRow, error) {
	return p.undos(`WHERE order_id = $1 ORDER BY seq, undo_id FOR UPDATE`, orderID)
}

func (p *pgUndoTx) SaveUndo(r UndoRow) error {
	u := r.Undo
	tag, err := p.tx.Exec(p.ctx, `INSERT INTO payment_undos (undo_id, order_id, seller_id, payment_id, transfer_id, return_id, seq, kind,
			channel, borne_by, before_value, asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods,
			order_value, goods_paid, goods_undone, all_goods_undone, state, code, transfer_state, cash_state, late_money, commission_back,
			seller_net, version, decided_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26,
			$27, $28, $29, $30, $31, $32)
		ON CONFLICT (undo_id) DO UPDATE SET (order_id, seller_id, payment_id, transfer_id, return_id, seq, kind, channel, borne_by,
			before_value, asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value,
			goods_paid, goods_undone, all_goods_undone, state, code, transfer_state, cash_state, late_money, commission_back, seller_net,
			version, decided_at, updated_at) =
			(EXCLUDED.order_id, EXCLUDED.seller_id, EXCLUDED.payment_id, EXCLUDED.transfer_id, EXCLUDED.return_id, EXCLUDED.seq,
			EXCLUDED.kind, EXCLUDED.channel, EXCLUDED.borne_by, EXCLUDED.before_value, EXCLUDED.asked_value, EXCLUDED.goods_value,
			EXCLUDED.shipping_value, EXCLUDED.money, EXCLUDED.xu, EXCLUDED.platform_voucher, EXCLUDED.platform_voucher_goods,
			EXCLUDED.order_value, EXCLUDED.goods_paid, EXCLUDED.goods_undone, EXCLUDED.all_goods_undone, EXCLUDED.state, EXCLUDED.code,
			EXCLUDED.transfer_state, EXCLUDED.cash_state, EXCLUDED.late_money, EXCLUDED.commission_back, EXCLUDED.seller_net,
			EXCLUDED.version, EXCLUDED.decided_at, EXCLUDED.updated_at)
		WHERE payment_undos.order_id = EXCLUDED.order_id`,
		u.ID, u.OrderID, u.SellerID, nullIfEmpty(r.PaymentID), nullIfEmpty(r.TransferID), u.ReturnID, u.Seq, enumtext.Of(u.Kind),
		enumtext.Of(u.Channel), enumtext.Of(u.BorneBy), u.Before, u.Asked, u.Goods, u.Shipping, u.Money, u.Xu, u.Voucher, u.VoucherGoods,
		u.OrderValue, u.GoodsPaid, u.GoodsUndone, u.AllGoodsUndone, enumtext.Of(r.State), enumtext.Of(r.Code), enumtext.Of(r.Transfer),
		enumtext.Of(r.CashState), r.LateMoney, r.CommissionBack, r.SellerNet, r.Version, u.DecidedAt, r.ChangedAt)
	if err != nil {
		return fmt.Errorf("save undo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errUndoOfAnotherOrder(u.ID)
	}
	return nil
}

func (p *pgUndoTx) Sale(orderID string) (SaleRecord, bool, error) {
	var out SaleRecord
	err := p.tx.QueryRow(p.ctx, `SELECT b.seller_id, COALESCE(SUM(e.amount) FILTER (WHERE e.account = $2), 0)::BIGINT
		FROM ledger_batches b JOIN ledger_entries e USING (batch_id) WHERE b.batch_id = $1 GROUP BY b.seller_id`,
		"sale:"+orderID, string(books.Commission)).Scan(&out.SellerID, &out.Commission)
	if errors.Is(err, pgx.ErrNoRows) {
		return SaleRecord{}, false, nil
	}
	if err != nil {
		return SaleRecord{}, false, fmt.Errorf("read sale: %w", err)
	}
	return out, true, nil
}

func (p *pgUndoTx) CashSale(orderID string) (bool, error) {
	var found bool
	if err := p.tx.QueryRow(p.ctx, `SELECT EXISTS (SELECT 1 FROM cod_sales WHERE order_id = $1)`, orderID).Scan(&found); err != nil {
		return false, fmt.Errorf("read cash sale: %w", err)
	}
	return found, nil
}

func (p *pgUndoTx) InsertCashSale(sale CodSale) (bool, error) {
	tag, err := p.tx.Exec(p.ctx, `INSERT INTO cod_sales (order_id, seller_id, cash_amount, xu_amount, voucher_amount)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (order_id) DO NOTHING`, sale.OrderID, sale.SellerID, sale.Cash, sale.Xu, sale.Voucher)
	if err != nil {
		return false, fmt.Errorf("store cod sale: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (p *pgUndoTx) OrderBatches(orderID string) ([]books.Batch, error) {
	return batchesWhere(p.ctx, p.tx, `b.order_id = $1`, orderID)
}

func (p *pgUndoTx) Answer(a UndoAnswer) error {
	row, err := p.answer(a)
	if err != nil {
		return err
	}
	return p.outbox.EnqueueTx(p.ctx, p.tx, row)
}

func isSettled(s PaymentStatus) bool { return slices.Contains(settledPayments, s) }

// IsSettled says that a payment in this status holds money of a sale.
func IsSettled(s PaymentStatus) bool { return isSettled(s) }

// IsVoidable says that a payment in this status can be voided.
func IsVoidable(s PaymentStatus) bool { return slices.Contains(voidablePayments, s) }
