package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	Repeatable            bool
	Lines                 []UndoLine
	Asked                 int64
	StockState            orderv1.UndoStockState
	StockStateAt          time.Time
	Disputed              bool
	Holds                 Holds
	AwardedValue          int64
	RuledAt               *time.Time
	GoodwillReason        orderv1.GoodwillReason
	CloseReason           orderv1.CaseCloseReason
}

type UndoLine struct {
	ItemID         string
	Quantity       int32
	GoodsValue     int64
	CountsAsUndone bool
	Restock        *int32
}

// UndoAsk is one decision. Return is the claim of a return as it was before the decision, or the claim written with a
// goodwill refund in cash. Goodwill is nil for a cancel and a return.
type UndoAsk struct {
	Actor    orderv1.UndoActor
	Return   *OrderReturn
	Goodwill *Goodwill
	BorneBy  orderv1.UndoBearer
	ByID     string
	Award    *ClaimAward
	At       time.Time
}

type AwardLine struct {
	ItemID         string
	Quantity       int32
	CountsAsUndone bool
}

type ClaimAward struct {
	Goods, Shipping int64
	ShippingDue     bool
	Lines           []AwardLine
}

// Before is what stands in the way of an undo: the open returns, and whether an earlier undo closed the goods.
type Before struct {
	ReservedGoods, ReservedShipping int64
	GoodsClosed                     bool
	Units, NotCounted               []int64
}

type DecidedUndo struct {
	Undo                                       Undo
	Order                                      Order
	GoodsUndone, ShippingUndone, VoucherUndone int64
	AskedValue                                 int64
	ReturnReason                               orderv1.ReturnReason
	ReturnKind                                 orderv1.ReturnKind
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

func (o Order) calc() (undocalc.Calc, error) {
	calc, err := undocalc.New(o.sale())
	if err != nil {
		return undocalc.Calc{}, err
	}
	quantities, values := make([]int64, len(o.Items)), make([]int64, len(o.Items))
	for i, item := range o.Items {
		quantities[i], values[i] = int64(item.Quantity), item.GoodsValue
	}
	return calc.WithLines(quantities, values)
}

func (o Order) unitsLeft(undone []int64) []int64 {
	left := make([]int64, len(o.Items))
	for i, item := range o.Items {
		left[i] = int64(item.Quantity)
		if undone != nil {
			left[i] -= undone[i]
		}
	}
	return left
}

func (o Order) lineOf(itemID string) (int, bool) {
	i := slices.IndexFunc(o.Items, func(item OrderItem) bool { return item.ID == itemID })
	return i, i >= 0
}

func (o Order) askOfAward(a ClaimAward) (undocalc.Ask, error) {
	ask := undocalc.Ask{GoodsAtMost: &a.Goods, Shipping: a.Shipping, ShippingDue: a.ShippingDue}
	if len(a.Lines) == 0 {
		ask.FreeGoods = a.Goods
		return ask, nil
	}
	ask.Units, ask.NotCounted = make([]int64, len(o.Items)), make([]int64, len(o.Items))
	for _, line := range a.Lines {
		i, ok := o.lineOf(line.ItemID)
		if !ok {
			return undocalc.Ask{}, fmt.Errorf("line %q is not of the order", line.ItemID)
		}
		ask.Units[i] += int64(line.Quantity)
		if !line.CountsAsUndone {
			ask.NotCounted[i] += int64(line.Quantity)
		}
	}
	return ask, nil
}

func (o Order) askedValue(claim OrderReturn, award ClaimAward, ask undocalc.Ask, before Before) int64 {
	if len(award.Lines) == 0 && len(claim.Lines) == 0 {
		return claim.RefundAmount
	}
	var asked int64
	all := true
	for i, item := range o.Items {
		var undone, skipped, n int64
		if before.Units != nil {
			undone = before.Units[i]
		}
		if before.NotCounted != nil {
			skipped = before.NotCounted[i]
		}
		if ask.Units != nil {
			n = ask.Units[i]
		}
		if ask.NotCounted != nil {
			skipped += ask.NotCounted[i]
		}
		asked += worthOfUnits(item, undone, n)
		all = all && undone+n == int64(item.Quantity) && skipped == 0
	}
	if all && award.ShippingDue {
		asked += o.ShippingPaid
	}
	return asked
}

// FillPaid mirrors the generated columns of migration 0006, for orders that were not read from Postgres.
func (o *Order) FillPaid() {
	o.ShippingPaid = min(o.ShippingFee, o.Value())
	o.GoodsPaid = o.Value() - o.ShippingPaid
}

// PlanUndo is the calculation of an undo without a store.
func PlanUndo(o Order, ask UndoAsk, before Before) (DecidedUndo, error) {
	calc, err := o.calc()
	if err != nil {
		return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: %w", o.ID, ErrUndoImpossible, err)
	}
	done := undocalc.Done{
		Goods: o.UndoneGoods, Shipping: o.UndoneShipping, GoodsClosed: before.GoodsClosed,
		Units: before.Units, NotCounted: before.NotCounted,
	}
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
		u.Note, u.GoodwillReason = g.Note, g.Reason
		if ret != nil {
			u.ReturnID = ret.ID
		}
		d.AskedValue = g.Goods + g.Shipping
		calcAsk = undocalc.Ask{
			FreeGoods: g.Goods, Shipping: g.Shipping,
			ReservedGoods: before.ReservedGoods, ReservedShipping: before.ReservedShipping,
		}
	case ret != nil:
		if ask.Award == nil {
			return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: a return without an award", o.ID, ErrUndoImpossible)
		}
		u.ID, u.ReturnID, u.Kind = "return:"+ret.ID, ret.ID, orderv1.UndoKind_UNDO_KIND_RETURN
		d.ReturnReason, d.ReturnKind = ret.ReasonCode, ret.Kind
		if calcAsk, err = o.askOfAward(*ask.Award); err != nil {
			return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: %w", o.ID, ErrUndoImpossible, err)
		}
		u.Asked = o.askedValue(*ret, *ask.Award, calcAsk, before)
		d.AskedValue = u.Asked
		calcAsk.ReservedGoods, calcAsk.ReservedShipping = before.ReservedGoods, before.ReservedShipping
	}
	parts, next, err := calc.Decide(done, calcAsk)
	if err != nil {
		return DecidedUndo{}, fmt.Errorf("undo of order %q: %w: %w", o.ID, ErrUndoImpossible, err)
	}
	u.AllGoodsUndone = next.GoodsClosed
	u.StockState, u.StockStateAt = orderv1.UndoStockState_UNDO_STOCK_STATE_NONE, now
	if ask.Goodwill == nil && ask.Return != nil && len(ask.Award.Lines) > 0 {
		values := calc.LineParts(done, calcAsk.Units, parts.Goods)
		for _, line := range ask.Award.Lines {
			i, _ := o.lineOf(line.ItemID)
			u.Lines = append(u.Lines, UndoLine{ItemID: line.ItemID, Quantity: line.Quantity, GoodsValue: values[i], CountsAsUndone: line.CountsAsUndone})
		}
		u.StockState = orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER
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
	if u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED {
		u.RuledAt = &now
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

// decideUndo writes the undo of o. The caller holds the row lock of o and read o after taking it.
func (w undoWriter) decideUndo(ctx context.Context, tx pgx.Tx, o Order, ask UndoAsk) (DecidedUndo, error) {
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return DecidedUndo{}, err
	}
	d, err := PlanDecision(in, ask)
	if err != nil {
		return DecidedUndo{}, err
	}
	return w.writeUndo(ctx, tx, d)
}

func (w undoWriter) writeUndo(ctx context.Context, tx pgx.Tx, d DecidedUndo) (DecidedUndo, error) {
	o, u := d.Order, &d.Undo
	if _, err := tx.Exec(ctx, `UPDATE orders SET undone_goods = undone_goods + $2, undone_shipping = undone_shipping + $3, updated_at = now() WHERE id = $1`,
		o.ID, u.Goods, u.Shipping); err != nil {
		return DecidedUndo{}, fmt.Errorf("count the undo of order %q: %w", o.ID, err)
	}
	var returnID *string
	if u.ReturnID != "" {
		returnID = &u.ReturnID
	}
	if err := tx.QueryRow(ctx, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value,
			goods_value, shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, dispute_from, xu_owed, decided_at, borne_by, note, platform_voucher_goods, next_ask_at, booking_state_at, asked_value, stock_state, awarded_value, ruled_at, goodwill_reason)
		SELECT $1, $2, COALESCE(MAX(seq), 0) + 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29
		FROM order_undos WHERE order_id = $2 RETURNING seq`,
		u.ID, o.ID, enumtext.Of(u.Kind), returnID, enumtext.Of(u.Actor), enumtext.Of(u.Channel), u.Before, u.Value,
		u.Goods, u.Shipping, u.Money, u.Xu, u.Voucher, u.AllGoodsUndone, enumtext.Of(u.MoneyState), u.MoneyStateAt, u.DisputeFrom, u.XuOwed, u.DecidedAt, enumtext.Of(u.BorneBy), u.Note,
		u.VoucherGoods, u.DecidedAt.Add(askAgainAfter), u.BookingAt, u.Asked, enumtext.Of(u.StockState), u.AwardedValue, u.RuledAt, enumtext.Of(u.GoodwillReason)).Scan(&u.Seq); err != nil {
		return DecidedUndo{}, fmt.Errorf("insert undo %q: %w", u.ID, err)
	}
	for _, line := range u.Lines {
		if _, err := tx.Exec(ctx, `INSERT INTO order_undo_lines (undo_id, order_item_id, quantity, goods_value, counts_as_undone) VALUES ($1, $2, $3, $4, $5)`,
			u.ID, line.ItemID, line.Quantity, line.GoodsValue, line.CountsAsUndone); err != nil {
			return DecidedUndo{}, fmt.Errorf("insert the lines of undo %q: %w", u.ID, err)
		}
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
	u.Repeatable = len(body) > 0
	return d, nil
}

const undoColumns = `id, order_id, COALESCE(return_id, ''), seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
	money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, dispute_from, cash_reported_at, xu_owed, decided_at, borne_by,
	version, booking_state, booking_state_at, answer_code, late_money, seller_net, note, cash_close_note,
	COALESCE(length(decided_event), 0) > 0, asked_value, stock_state, stock_state_at, awarded_value, ruled_at, goodwill_reason, close_reason`

type withColumns struct {
	row  pgx.Row
	more []any
}

func (w withColumns) Scan(dest ...any) error { return w.row.Scan(append(dest, w.more...)...) }

func scanUndo(row pgx.Row, u *Undo) error {
	var kind, actor, channel, state, bearer, booking, code, stock, goodwill, closed string
	if err := row.Scan(&u.ID, &u.OrderID, &u.ReturnID, &u.Seq, &kind, &actor, &channel, &u.Before, &u.Value, &u.Goods, &u.Shipping,
		&u.Money, &u.Xu, &u.Voucher, &u.AllGoodsUndone, &state, &u.MoneyStateAt, &u.DisputeFrom, &u.CashReportedAt, &u.XuOwed, &u.DecidedAt, &bearer,
		&u.Version, &booking, &u.BookingAt, &code, &u.LateMoney, &u.SellerNet, &u.Note, &u.CloseNote, &u.Repeatable, &u.Asked, &stock, &u.StockStateAt, &u.AwardedValue, &u.RuledAt, &goodwill, &closed); err != nil {
		return err
	}
	u.Kind, _ = enumtext.Parse[orderv1.UndoKind](kind)
	u.GoodwillReason, _ = enumtext.Parse[orderv1.GoodwillReason](goodwill)
	u.CloseReason, _ = enumtext.Parse[orderv1.CaseCloseReason](closed)
	u.Actor, _ = enumtext.Parse[orderv1.UndoActor](actor)
	u.Channel, _ = enumtext.Parse[orderv1.UndoChannel](channel)
	u.MoneyState, _ = enumtext.Parse[orderv1.UndoMoneyState](state)
	u.BorneBy, _ = enumtext.Parse[orderv1.UndoBearer](bearer)
	u.Booking, _ = enumtext.Parse[paymentv1.UndoBookingState](booking)
	u.Refusal, _ = enumtext.Parse[paymentv1.UndoRefusal](code)
	u.StockState, _ = enumtext.Parse[orderv1.UndoStockState](stock)
	return nil
}

// attachUndos fills Undo of every return that has one.
func attachUndos(ctx context.Context, q rowQuerier, returns []OrderReturn) error {
	if len(returns) == 0 {
		return nil
	}
	ids, orderIDs := make([]string, len(returns)), make([]string, len(returns))
	at := make(map[string]int, len(returns))
	for i, r := range returns {
		ids[i], orderIDs[i], at[r.ID] = r.ID, r.OrderID, i
	}
	holds, err := readHolds(ctx, q, orderIDs)
	if err != nil {
		return err
	}
	for i := range returns {
		returns[i].setHolds(holds[returns[i].ID])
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
		u.setHolds(holds[u.ReturnID])
		returns[at[u.ReturnID]].Undo = u
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read the undos of returns: %w", err)
	}
	return nil
}
