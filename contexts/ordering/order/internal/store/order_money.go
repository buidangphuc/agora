package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// OrderMoney is what payment compares with its own books.
type OrderMoney struct {
	OrderID          string
	Status           OrderStatus
	PaymentMethod    int32
	TotalAmount      int64
	XuAmount         int64
	SellerID         string
	ItemsSubtotal    int64
	ShopDiscount     int64
	PlatformDiscount int64
	UpdatedAt        time.Time
	PaidOnline       bool
	RefundedReturns  []RefundedReturn
	ValuedReturns    []ValuedReturn
	Undos            []UndoMoney
	ReturnsClosedAt  *time.Time
}

// UndoMoney is one undo as payment compares it.
type UndoMoney struct {
	ID             string
	Seq            int32
	Kind           orderv1.UndoKind
	Channel        orderv1.UndoChannel
	BorneBy        orderv1.UndoBearer
	Before         int64
	Goods          int64
	Shipping       int64
	Money          int64
	Xu             int64
	Voucher        int64
	VoucherGoods   int64
	AllGoodsUndone bool
	BookingState   paymentv1.UndoBookingState
	AnswerVersion  int32
	MoneyState     orderv1.UndoMoneyState
	DecidedAt      time.Time
}

type RefundedReturn struct {
	ID     string
	UndoID string
	Amount int64
}

// ValuedReturn is what a return of an unpaid order takes back of its platform share.
type ValuedReturn struct {
	ID      string
	Xu      int64
	Voucher int64
}

// OrderMoneyCursor is the position after an order; the zero value is the start.
type OrderMoneyCursor struct {
	UpdatedAt time.Time
	ID        string
}

func (m OrderMoney) Cursor() OrderMoneyCursor {
	return OrderMoneyCursor{UpdatedAt: m.UpdatedAt, ID: m.OrderID}
}

const orderMoneyColumns = `id, status, payment_method, total_amount, xu_amount, seller_id, items_subtotal,
	discount_amount - platform_discount_amount, platform_discount_amount, paid_at IS NOT NULL, returns_closed_at, `

// ListOrderMoney returns the orders that changed or were released, or whose
// returns or undos changed, in [from, to) after the cursor, oldest change first. UpdatedAt is that change.
func (r *PostgresOrderRepository) ListOrderMoney(ctx context.Context, from, to time.Time, after OrderMoneyCursor, limit int) ([]OrderMoney, error) {
	return r.orderMoney(ctx, `SELECT `+orderMoneyColumns+`changed_at FROM (
			SELECT id AS changed_id, MAX(at) AS changed_at FROM (
				SELECT id, updated_at AS at FROM orders WHERE updated_at >= $1 AND updated_at < $2
				UNION ALL
				SELECT order_id, updated_at FROM order_returns WHERE updated_at >= $1 AND updated_at < $2
				UNION ALL
				SELECT order_id, updated_at FROM order_undos WHERE updated_at >= $1 AND updated_at < $2
				UNION ALL
				SELECT id, returns_closed_at FROM orders WHERE returns_closed_at >= $1 AND returns_closed_at < $2
			) c GROUP BY id
		) l JOIN orders ON id = changed_id
		WHERE (changed_at, id) > ($3, $4) ORDER BY changed_at, id LIMIT $5`, from, to, after.UpdatedAt, after.ID, limit)
}

// OrderMoneyByIDs returns the named orders; unknown ids are left out.
func (r *PostgresOrderRepository) OrderMoneyByIDs(ctx context.Context, ids []string) ([]OrderMoney, error) {
	return r.orderMoney(ctx, `SELECT `+orderMoneyColumns+`updated_at FROM orders WHERE id = ANY($1) ORDER BY updated_at, id`, ids)
}

func (r *PostgresOrderRepository) orderMoney(ctx context.Context, sql string, args ...any) ([]OrderMoney, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list order money: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderMoney, error) {
		var m OrderMoney
		err := row.Scan(&m.OrderID, &m.Status, &m.PaymentMethod, &m.TotalAmount, &m.XuAmount, &m.SellerID, &m.ItemsSubtotal,
			&m.ShopDiscount, &m.PlatformDiscount, &m.PaidOnline, &m.ReturnsClosedAt, &m.UpdatedAt)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("read order money: %w", err)
	}
	at := make(map[string]int, len(orders))
	ids := make([]string, len(orders))
	for i, m := range orders {
		at[m.OrderID], ids[i] = i, m.OrderID
	}
	rows, err = r.pool.Query(ctx, `SELECT order_id, id, COALESCE(return_id, ''), channel, value, xu, platform_voucher
		FROM order_undos WHERE order_id = ANY($1) AND kind = ANY($2) AND channel <> $3 ORDER BY return_id, id`,
		ids, []string{enumtext.Of(orderv1.UndoKind_UNDO_KIND_RETURN), enumtext.Of(orderv1.UndoKind_UNDO_KIND_GOODWILL)},
		enumtext.Of(orderv1.UndoChannel_UNDO_CHANNEL_NONE))
	if err != nil {
		return nil, fmt.Errorf("list returns: %w", err)
	}
	var orderID, undoID, channel string
	var ret ValuedReturn
	var value int64
	if _, err := pgx.ForEachRow(rows, []any{&orderID, &undoID, &ret.ID, &channel, &value, &ret.Xu, &ret.Voucher}, func() error {
		m := &orders[at[orderID]]
		if channel == enumtext.Of(orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER) {
			m.RefundedReturns = append(m.RefundedReturns, RefundedReturn{ID: ret.ID, UndoID: undoID, Amount: value})
		} else {
			m.ValuedReturns = append(m.ValuedReturns, ret)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read returns: %w", err)
	}
	if err := r.attachUndoMoney(ctx, orders, at, ids); err != nil {
		return nil, err
	}
	return orders, nil
}

func (r *PostgresOrderRepository) attachUndoMoney(ctx context.Context, orders []OrderMoney, at map[string]int, ids []string) error {
	rows, err := r.pool.Query(ctx, `SELECT order_id, id, seq, kind, channel, borne_by, before_value, goods_value, shipping_value, money, xu,
			platform_voucher, platform_voucher_goods, all_goods_undone, booking_state, answer_version, money_state, decided_at
		FROM order_undos WHERE order_id = ANY($1) ORDER BY order_id, seq`, ids)
	if err != nil {
		return fmt.Errorf("list undos: %w", err)
	}
	var orderID, kind, channel, bearer, booking, state string
	var u UndoMoney
	if _, err := pgx.ForEachRow(rows, []any{
		&orderID, &u.ID, &u.Seq, &kind, &channel, &bearer, &u.Before, &u.Goods, &u.Shipping, &u.Money, &u.Xu,
		&u.Voucher, &u.VoucherGoods, &u.AllGoodsUndone, &booking, &u.AnswerVersion, &state, &u.DecidedAt,
	}, func() error {
		u.Kind, _ = enumtext.Parse[orderv1.UndoKind](kind)
		u.Channel, _ = enumtext.Parse[orderv1.UndoChannel](channel)
		u.BorneBy, _ = enumtext.Parse[orderv1.UndoBearer](bearer)
		u.BookingState, _ = enumtext.Parse[paymentv1.UndoBookingState](booking)
		u.MoneyState, _ = enumtext.Parse[orderv1.UndoMoneyState](state)
		orders[at[orderID]].Undos = append(orders[at[orderID]].Undos, u)
		return nil
	}); err != nil {
		return fmt.Errorf("read undos: %w", err)
	}
	return nil
}
