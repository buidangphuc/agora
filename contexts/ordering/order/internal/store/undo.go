package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

// ApprovedCashGrace is how long the seller has to give the cash of an approved return before the buyer can dispute it.
const ApprovedCashGrace = 3 * 24 * time.Hour

var ErrUndoImpossible = errors.New("the undo of the order cannot be calculated")

type Undo struct {
	ID, OrderID, ReturnID string
	Seq                   int32
	Kind                  orderv1.UndoKind
	Actor                 orderv1.UndoActor
	Channel               orderv1.UndoChannel
	Before, Value         int64
	Goods, Shipping       int64
	Money, Xu, Voucher    int64
	VoucherGoods          int64
	AllGoodsUndone        bool
	MoneyState            orderv1.UndoMoneyState
	MoneyStateAt          time.Time
	DisputeFrom           *time.Time
	CashReportedAt        *time.Time
	XuOwed                bool
	DecidedAt             time.Time
	BorneBy               orderv1.UndoBearer
	Version               int32
	Booking               paymentv1.UndoBookingState
	BookingAt             time.Time
	Refusal               paymentv1.UndoRefusal
	LateMoney, SellerNet  int64
	Note, CloseNote       string
}

// UndoAsk is one decision. Return is the claim of a return as it was before the decision, or the claim written with a
// goodwill refund in cash. Goodwill is nil for a cancel and a return.
type UndoAsk struct {
	Actor    orderv1.UndoActor
	Return   *OrderReturn
	Goodwill *Goodwill
	BorneBy  orderv1.UndoBearer
	ByID     string
}

// Before is what stands in the way of an undo: the open returns, and whether an earlier undo closed the goods.
type Before struct {
	ReservedGoods, ReservedShipping int64
	GoodsClosed                     bool
}

type DecidedUndo struct {
	Undo                                       Undo
	Order                                      Order
	GoodsUndone, ShippingUndone, VoucherUndone int64
	AskedValue                                 int64
	ReturnReason                               orderv1.ReturnReason
	By                                         By
	ClosesGoods                                bool
}

type UndoOutboxBuilder func(DecidedUndo) (outbox.Row, []byte, error)

func WithUndoOutbox(b UndoOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.undoOutbox = b }
}

func WithReturnUndoOutbox(b UndoOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.undoOutbox = b }
}

func (o Order) sale() undocalc.Sale {
	shop := max(0, o.DiscountAmount-o.PlatformDiscountAmount)
	paid := o.Value() + o.PlatformDiscountAmount + shop
	fee := min(o.ShippingFee, paid)
	return undocalc.Sale{
		Lines: []undocalc.Line{{Quantity: 1, Net: paid - fee}}, ShopDiscount: shop,
		ShippingFee: fee, PlatformVoucher: o.PlatformDiscountAmount, Xu: o.XuAmount,
	}
}

// FillPaid mirrors the generated columns of migration 0006, for orders that were not read from Postgres.
func (o *Order) FillPaid() {
	o.ShippingPaid = min(o.ShippingFee, o.Value())
	o.GoodsPaid = o.Value() - o.ShippingPaid
}

// PlanUndo is the calculation of an undo without a store.
func PlanUndo(o Order, ask UndoAsk, before Before) (DecidedUndo, error) {
	calc, err := undocalc.New(o.sale())
	if err != nil {
		return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: %w", o.ID, ErrUndoImpossible, err)
	}
	done := undocalc.Done{Goods: o.UndoneGoods, Shipping: o.UndoneShipping, GoodsClosed: before.GoodsClosed}
	now := time.Now().UTC()
	u := Undo{
		ID: "cancel:" + o.ID, OrderID: o.ID, Kind: orderv1.UndoKind_UNDO_KIND_CANCEL, Actor: ask.Actor,
		Before: o.UndoneGoods + o.UndoneShipping, MoneyStateAt: now, DecidedAt: now,
		BorneBy: bearerOrSeller(ask.BorneBy),
		Version: 1, Booking: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING, BookingAt: now,
	}
	d := DecidedUndo{Order: o, By: By{Role: ask.Actor, ID: ask.ByID}}
	calcAsk := undocalc.Ask{Cancel: true}
	u.AllGoodsUndone = true
	switch ret, g := ask.Return, ask.Goodwill; {
	case g != nil:
		u.ID, u.Kind, u.BorneBy = g.UndoID(), orderv1.UndoKind_UNDO_KIND_GOODWILL, g.Bearer()
		u.Note = g.Note
		if ret != nil {
			u.ReturnID = ret.ID
		}
		d.AskedValue = g.Goods + g.Shipping
		u.AllGoodsUndone = o.GoodsPaid > 0 && o.UndoneGoods+g.Goods == o.GoodsPaid
		calcAsk = undocalc.Ask{
			FreeGoods: g.Goods, Shipping: g.Shipping,
			ReservedGoods: before.ReservedGoods, ReservedShipping: before.ReservedShipping,
		}
	case ret != nil:
		u.ID, u.ReturnID, u.Kind = "return:"+ret.ID, ret.ID, orderv1.UndoKind_UNDO_KIND_RETURN
		d.AskedValue, d.ReturnReason = ret.RefundAmount, ret.ReasonCode
		goods := min(ret.GoodsAmount, max(0, o.GoodsPaid-o.UndoneGoods-before.ReservedGoods))
		asked := ret.RefundAmount - goods
		shipping := min(asked, max(0, o.ShippingPaid-o.UndoneShipping-before.ReservedShipping))
		u.AllGoodsUndone = o.GoodsPaid > 0 && o.UndoneGoods+goods == o.GoodsPaid ||
			o.GoodsPaid == 0 && o.UndoneShipping+shipping == o.ShippingPaid
		calcAsk = undocalc.Ask{
			FreeGoods: ret.GoodsAmount, Shipping: asked,
			ReservedGoods: before.ReservedGoods, ReservedShipping: before.ReservedShipping,
		}
	}
	if !calcAsk.Cancel && u.AllGoodsUndone {
		calcAsk.Units = []int64{1}
	}
	parts, next, err := calc.Decide(done, calcAsk)
	if err != nil {
		return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: %w", o.ID, ErrUndoImpossible, err)
	}
	u.Goods, u.Shipping, u.Value = parts.Goods, parts.Shipping, parts.Goods+parts.Shipping
	u.Money, u.Xu, u.Voucher, u.VoucherGoods = parts.Money, parts.Xu, parts.Voucher, parts.GoodsVoucher
	switch {
	case o.PaidAt != nil:
		u.Channel, u.MoneyState = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND
	case ask.Return == nil:
		u.Channel, u.MoneyState = orderv1.UndoChannel_UNDO_CHANNEL_NONE, orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED
	default:
		u.Channel, u.MoneyState = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
		switch {
		case ask.Actor == orderv1.UndoActor_UNDO_ACTOR_DISPUTE:
			u.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
		case ask.Goodwill != nil:
			from := now.Add(ApprovedCashGrace)
			u.DisputeFrom = &from
		default:
			from := ask.Return.StatusChangedAt.Add(ApprovedCashGrace)
			u.DisputeFrom = &from
		}
	}
	if u.Money == 0 {
		u.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND
	}
	u.XuOwed = u.Xu > 0
	d.Undo, d.GoodsUndone, d.ShippingUndone, d.VoucherUndone = u, next.Goods, next.Shipping, calc.Undone(next).Voucher
	d.ClosesGoods = next.GoodsClosed && !before.GoodsClosed
	return d, nil
}

func bearerOrSeller(b orderv1.UndoBearer) orderv1.UndoBearer {
	if b == orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED {
		return orderv1.UndoBearer_UNDO_BEARER_SELLER
	}
	return b
}

type undoWriter struct {
	outbox *outbox.Store
	build  UndoOutboxBuilder
}

func beforeUndo(ctx context.Context, tx pgx.Tx, o Order, ask UndoAsk) (Before, error) {
	var before Before
	var err error
	switch {
	case ask.Goodwill != nil:
		before.ReservedGoods, before.ReservedShipping, err = reservedAmounts(ctx, tx, o.ID, "", goodwillReserves(o)...)
	case ask.Return != nil:
		before.ReservedGoods, before.ReservedShipping, err = reservedAmounts(ctx, tx, o.ID, ask.Return.ID)
	}
	if err != nil {
		return Before{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_undos WHERE order_id = $1 AND all_goods_undone)`, o.ID).Scan(&before.GoodsClosed); err != nil {
		return Before{}, fmt.Errorf("read the closed goods of order %q: %w", o.ID, err)
	}
	return before, nil
}

// decideUndo writes the undo of o. The caller holds the row lock of o and read o after taking it.
func (w undoWriter) decideUndo(ctx context.Context, tx pgx.Tx, o Order, ask UndoAsk) (DecidedUndo, error) {
	before, err := beforeUndo(ctx, tx, o, ask)
	if err != nil {
		return DecidedUndo{}, err
	}
	d, err := PlanUndo(o, ask, before)
	if err != nil {
		return DecidedUndo{}, err
	}
	u := &d.Undo
	if _, err := tx.Exec(ctx, `UPDATE orders SET undone_goods = undone_goods + $2, undone_shipping = undone_shipping + $3, updated_at = now() WHERE id = $1`,
		o.ID, u.Goods, u.Shipping); err != nil {
		return DecidedUndo{}, fmt.Errorf("count the undo of order %q: %w", o.ID, err)
	}
	var returnID *string
	if u.ReturnID != "" {
		returnID = &u.ReturnID
	}
	if err := tx.QueryRow(ctx, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value,
			goods_value, shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, dispute_from, xu_owed, decided_at, borne_by, note, platform_voucher_goods, next_ask_at, booking_state_at)
		SELECT $1, $2, COALESCE(MAX(seq), 0) + 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24
		FROM order_undos WHERE order_id = $2 RETURNING seq`,
		u.ID, o.ID, enumtext.Of(u.Kind), returnID, enumtext.Of(u.Actor), enumtext.Of(u.Channel), u.Before, u.Value,
		u.Goods, u.Shipping, u.Money, u.Xu, u.Voucher, u.AllGoodsUndone, enumtext.Of(u.MoneyState), u.MoneyStateAt, u.DisputeFrom, u.XuOwed, u.DecidedAt, enumtext.Of(u.BorneBy), u.Note,
		u.VoucherGoods, u.DecidedAt.Add(askAgainAfter), u.BookingAt).Scan(&u.Seq); err != nil {
		return DecidedUndo{}, fmt.Errorf("insert undo %q: %w", u.ID, err)
	}
	if w.build == nil {
		return d, nil
	}
	row, body, err := w.build(d)
	if err != nil {
		return DecidedUndo{}, fmt.Errorf("build undo decided outbox row: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_undos SET decided_event = $2 WHERE id = $1`, u.ID, body); err != nil {
		return DecidedUndo{}, fmt.Errorf("keep the event of undo %q: %w", u.ID, err)
	}
	if err := w.outbox.EnqueueTx(ctx, tx, row); err != nil {
		return DecidedUndo{}, err
	}
	return d, nil
}

func reservedAmounts(ctx context.Context, tx pgx.Tx, orderID, exceptReturnID string, also ...ReturnStatus) (goods, shipping int64, err error) {
	open := []int32{int32(ReturnStatusPending), int32(ReturnStatusApproved)}
	largest := []int32{}
	for _, s := range also {
		largest = append(largest, int32(s))
	}
	if err := tx.QueryRow(ctx, `SELECT
		GREATEST(COALESCE(SUM(goods_amount) FILTER (WHERE status = ANY($3)), 0), COALESCE(MAX(goods_amount) FILTER (WHERE status = ANY($4)), 0))::BIGINT,
		GREATEST(COALESCE(SUM(shipping_amount) FILTER (WHERE status = ANY($3)), 0), COALESCE(MAX(shipping_amount) FILTER (WHERE status = ANY($4)), 0))::BIGINT
		FROM order_returns WHERE order_id = $1 AND id <> $2`,
		orderID, exceptReturnID, open, largest).Scan(&goods, &shipping); err != nil {
		return 0, 0, fmt.Errorf("sum the open returns of order %q: %w", orderID, err)
	}
	return goods, shipping, nil
}

const undoColumns = `id, order_id, COALESCE(return_id, ''), seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
	money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, dispute_from, cash_reported_at, xu_owed, decided_at, borne_by,
	version, booking_state, booking_state_at, answer_code, late_money, seller_net, note, cash_close_note`

type withColumns struct {
	row  pgx.Row
	more []any
}

func (w withColumns) Scan(dest ...any) error { return w.row.Scan(append(dest, w.more...)...) }

func scanUndo(row pgx.Row, u *Undo) error {
	var kind, actor, channel, state, bearer, booking, code string
	if err := row.Scan(&u.ID, &u.OrderID, &u.ReturnID, &u.Seq, &kind, &actor, &channel, &u.Before, &u.Value, &u.Goods, &u.Shipping,
		&u.Money, &u.Xu, &u.Voucher, &u.AllGoodsUndone, &state, &u.MoneyStateAt, &u.DisputeFrom, &u.CashReportedAt, &u.XuOwed, &u.DecidedAt, &bearer,
		&u.Version, &booking, &u.BookingAt, &code, &u.LateMoney, &u.SellerNet, &u.Note, &u.CloseNote); err != nil {
		return err
	}
	u.Kind, _ = enumtext.Parse[orderv1.UndoKind](kind)
	u.Actor, _ = enumtext.Parse[orderv1.UndoActor](actor)
	u.Channel, _ = enumtext.Parse[orderv1.UndoChannel](channel)
	u.MoneyState, _ = enumtext.Parse[orderv1.UndoMoneyState](state)
	u.BorneBy, _ = enumtext.Parse[orderv1.UndoBearer](bearer)
	u.Booking, _ = enumtext.Parse[paymentv1.UndoBookingState](booking)
	u.Refusal, _ = enumtext.Parse[paymentv1.UndoRefusal](code)
	return nil
}

// attachUndos fills Undo of every return that has one.
func attachUndos(ctx context.Context, q rowQuerier, returns []OrderReturn) error {
	if len(returns) == 0 {
		return nil
	}
	ids := make([]string, len(returns))
	at := make(map[string]int, len(returns))
	for i, r := range returns {
		ids[i], at[r.ID] = r.ID, i
	}
	rows, err := q.Query(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE return_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("read the undos of returns: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		u := &Undo{}
		if err := scanUndo(rows, u); err != nil {
			return fmt.Errorf("read the undo of a return: %w", err)
		}
		returns[at[u.ReturnID]].Undo = u
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read the undos of returns: %w", err)
	}
	return nil
}
