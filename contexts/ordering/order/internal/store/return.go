package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

var (
	ErrReturnNotFound = errors.New("order return not found")
	// ErrReturnStatusConflict is returned by TransitionReturn when the return
	// exists but is no longer in the expected source status at the moment of the
	// write (a lost compare-and-set).
	ErrReturnStatusConflict = errors.New("return status changed concurrently")
	// ErrReturnExceedsRemainder is returned by CreateReturnCapped when the
	// requested amount is above the order's returnable remainder.
	ErrReturnExceedsRemainder = errors.New("refund amount exceeds the order's returnable remainder")
	// ErrNoReturnableRemainder is returned by CreateReturnCapped for a request
	// without an amount when the order's non-rejected returns already cover its total.
	ErrNoReturnableRemainder = errors.New("order has no returnable amount left")
	ErrOrderNotReturnable    = errors.New("order is not in a returnable status")
	ErrReturnWindowClosed    = errors.New("return window closed")
)

type ReturnStatus int32

const (
	ReturnStatusUnspecified   ReturnStatus = 0
	ReturnStatusPending       ReturnStatus = 1
	ReturnStatusApproved      ReturnStatus = 2
	ReturnStatusRejected      ReturnStatus = 3
	ReturnStatusRefundDecided ReturnStatus = 6
)

const ReturnClaimWindow = 7 * 24 * time.Hour

type OrderReturn struct {
	ID              string
	OrderID         string
	BuyerID         string
	SellerID        string
	Reason          string
	RefundAmount    int64
	Status          ReturnStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
	StatusChangedAt time.Time
	// AutoApproveAt is when an unanswered PENDING return is approved by the sweep;
	// nil when no auto-approve window is configured (or the return predates it).
	AutoApproveAt *time.Time
	AutoRefundAt  *time.Time

	ReasonCode     orderv1.ReturnReason
	GoodsAmount    int64
	ShippingAmount int64
	Undo           *Undo
	Kind           orderv1.ReturnKind
}

type ReturnRepository interface {
	// CreateReturn inserts a return without the per-order cap (fixtures only; the
	// service uses CreateReturnCapped).
	CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error)
	// CreateReturnCapped inserts ret only if its RefundAmount fits the order's
	// returnable remainder: what was paid, less what is undone and the amounts of the
	// open returns. A RefundAmount <= 0 means "the remainder".
	// The check and the insert are serialised per order (the order row is locked
	// FOR UPDATE in Postgres, the repository mutex in memory). It returns
	// ErrReturnExceedsRemainder, ErrNoReturnableRemainder or ErrOrderNotFound.
	CreateReturnCapped(ctx context.Context, ret OrderReturn, now time.Time) (OrderReturn, error)
	ListClosableOrders(ctx context.Context, now time.Time, limit int) ([]string, error)
	CloseReturns(ctx context.Context, orderID string, now time.Time) (bool, error)
	GetReturn(ctx context.Context, id string) (OrderReturn, error)
	GetReturnByOrderID(ctx context.Context, orderID string) (OrderReturn, error)
	ListReturnsByBuyer(ctx context.Context, buyerID string) ([]OrderReturn, error)
	ListReturnsBySeller(ctx context.Context, sellerID string) ([]OrderReturn, error)
	// ListReturnsByOrder lists all returns of an order, newest first.
	ListReturnsByOrder(ctx context.Context, orderID string) ([]OrderReturn, error)
	// TransitionReturn approves or rejects: a compare-and-set that moves the return
	// from `from` to `to` only if its status at the moment of the write is `from`. It
	// returns ErrReturnNotFound or ErrReturnStatusConflict otherwise.
	TransitionReturn(ctx context.Context, id string, from, to ReturnStatus, actor orderv1.UndoActor) (OrderReturn, error)
	// RefundReturn decides the refund of an APPROVED return, with its undo and events.
	RefundReturn(ctx context.Context, id string, actor orderv1.UndoActor) (OrderReturn, error)
	// RefundGoodwill gives money of an order back without a request, as one undo under the lock of the order row. A
	// repeated refund id answers the stored undo.
	RefundGoodwill(ctx context.Context, orderID string, actor orderv1.UndoActor, g Goodwill, now time.Time) (Undo, error)
	// RuleReturn decides the refund of a PENDING, APPROVED or REJECTED return for a ruling.
	// It returns false for a return whose refund is decided already.
	RuleReturn(ctx context.Context, id string) (OrderReturn, bool, error)
	ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	CodReturnRepository
}

// ReturnRefund is a return whose refund was just decided, with the sale it
// refunds. Return is the row the compare-and-set returned (its RefundAmount is the
// stored amount and its UpdatedAt the transition time). GoodsAmount is what the buyer
// paid in money and xu without shipping; CumulativeRefunded is what is undone of the order, this
// return included.
type ReturnRefund struct {
	Return             OrderReturn
	Currency           string
	PaidAt             time.Time
	Items              []OrderItem
	GoodsAmount        int64
	CumulativeRefunded int64
	OrderTotal         int64
	OrderXu            int64
}

// RefundOutboxBuilder turns a won refund into the outbox row to persist alongside
// that transition (ADR-0013). Injected by internal/events so the repository stays
// free of an events dependency.
type RefundOutboxBuilder func(refund ReturnRefund) (outbox.Row, error)

// ReturnOutboxBuilder turns a created return into the outbox row to persist with it;
// currency is the order's currency.
type ReturnOutboxBuilder func(ret OrderReturn, currency string) (outbox.Row, error)

// ReturnChangedOutboxBuilder turns a return that got a status into the outbox row to persist with it.
type ReturnChangedOutboxBuilder func(ret OrderReturn, previous ReturnStatus, actor orderv1.UndoActor) (outbox.Row, error)

// UndoProgressedOutboxBuilder turns a moved cash of an undo into the outbox row to persist with it.
type UndoProgressedOutboxBuilder func(u Undo, ret OrderReturn, previous orderv1.UndoMoneyState) (outbox.Row, error)

// WithReturnChangedOutbox makes every status that a return gets write the row built by b in the same transaction.
func WithReturnChangedOutbox(b ReturnChangedOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.changedOutbox = b }
}

// WithUndoProgressedOutbox makes every move of the cash of an undo write the row built by b in the same transaction.
func WithUndoProgressedOutbox(b UndoProgressedOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.progressedOutbox = b }
}

// ReturnRepoOption customizes a return repository.
type ReturnRepoOption func(*returnRepoConfig)

type returnRepoConfig struct {
	closedOutbox       ReturnsClosedOutboxBuilder
	refundedOutbox     RefundOutboxBuilder
	requestedOutbox    ReturnOutboxBuilder
	settledOutbox      ReturnOutboxBuilder
	reversedOutbox     ReturnOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	undoOutbox         UndoOutboxBuilder
	changedOutbox      ReturnChangedOutboxBuilder
	progressedOutbox   UndoProgressedOutboxBuilder
	autoApproveAfter   time.Duration
	autoRefundAfter    time.Duration
	codFlagRule        CodFlagRule
}

// WithReturnAutoApproveAfter stamps auto_approve_at = created + d on every return created.
func WithReturnAutoApproveAfter(d time.Duration) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.autoApproveAfter = d }
}

func WithReturnAutoRefundAfter(d time.Duration) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.autoRefundAfter = d }
}

// WithReturnOutbox makes every decided refund of an order paid online write an
// outbox row built by b in the SAME transaction as the status update. A lost
// compare-and-set or any other transition writes nothing; if building or
// enqueueing the row fails, the transition is rolled back too.
func WithReturnOutbox(b RefundOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.refundedOutbox = b }
}

// WithReturnRequestedOutbox makes every created return write the row built by b in
// the same transaction as the insert.
func WithReturnRequestedOutbox(b ReturnOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.requestedOutbox = b }
}

func WithReturnSettledOutbox(b ReturnOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.settledOutbox = b }
}

func WithCodFlagRule(rule CodFlagRule) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.codFlagRule = rule }
}

func newReturnRepoConfig(opts []ReturnRepoOption) returnRepoConfig {
	var c returnRepoConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

func checkReturnable(status OrderStatus, windowEndsAt, closedAt *time.Time, now time.Time) error {
	switch {
	case closedAt != nil:
		return ErrReturnWindowClosed
	case status == OrderStatusShipped:
		return nil
	case status != OrderStatusCompleted:
		return ErrOrderNotReturnable
	case windowEndsAt != nil && !now.Before(*windowEndsAt):
		return ErrReturnWindowClosed
	}
	return nil
}

// ReturnRemainder applies the cap rule to the sum of the order's non-rejected
// returns, returning the amount to store. A positive amount above the remainder
// (including a remainder of 0) is ErrReturnExceedsRemainder; a defaulted amount
// with nothing left is ErrNoReturnableRemainder.
func ReturnRemainder(requested, orderTotal, taken int64) (int64, error) {
	remaining := orderTotal - taken
	if remaining < 0 {
		remaining = 0
	}
	if requested <= 0 {
		if remaining == 0 {
			return 0, ErrNoReturnableRemainder
		}
		return remaining, nil
	}
	if requested > remaining {
		return 0, fmt.Errorf("%w: requested %d, remaining %d", ErrReturnExceedsRemainder, requested, remaining)
	}
	return requested, nil
}

type PostgresReturnRepository struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
	returnRepoConfig
}

func NewPostgresReturnRepository(pool *pgxpool.Pool, ob *outbox.Store, opts ...ReturnRepoOption) *PostgresReturnRepository {
	return &PostgresReturnRepository{pool: pool, outbox: ob, returnRepoConfig: newReturnRepoConfig(opts)}
}

const (
	returnColumns = `id, order_id, buyer_id, seller_id, reason, refund_amount, status, created_at, updated_at, auto_approve_at, auto_refund_at, status_changed_at, reason_code, goods_amount, shipping_amount, kind`
)

func scanReturn(row pgx.Row, r *OrderReturn) error {
	var statusInt int32
	var code, kind string
	if err := row.Scan(&r.ID, &r.OrderID, &r.BuyerID, &r.SellerID, &r.Reason, &r.RefundAmount, &statusInt, &r.CreatedAt, &r.UpdatedAt, &r.AutoApproveAt, &r.AutoRefundAt, &r.StatusChangedAt,
		&code, &r.GoodsAmount, &r.ShippingAmount, &kind); err != nil {
		return err
	}
	r.ReasonCode, _ = enumtext.Parse[orderv1.ReturnReason](code)
	r.Status = ReturnStatus(statusInt)
	r.Kind, _ = enumtext.Parse[orderv1.ReturnKind](kind)
	return nil
}

func PrepareReturn(ret *OrderReturn, autoApproveAfter time.Duration) {
	if ret.ID == "" {
		ret.ID = uuid.NewString()
	}
	if ret.Status == 0 {
		ret.Status = ReturnStatusPending
	}
	if ret.Kind == orderv1.ReturnKind_RETURN_KIND_UNSPECIFIED {
		ret.Kind = orderv1.ReturnKind_RETURN_KIND_GOODS
	}
	ret.CreatedAt = time.Now()
	ret.UpdatedAt = ret.CreatedAt
	ret.StatusChangedAt = ret.CreatedAt
	ret.AutoApproveAt = stampAfter(ret.CreatedAt, autoApproveAfter)
	if ret.GoodsAmount+ret.ShippingAmount != ret.RefundAmount {
		ret.GoodsAmount, ret.ShippingAmount = ret.RefundAmount, 0
	}
}

const insertReturnSQL = `INSERT INTO order_returns (` + returnColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`

func insertReturnArgs(ret OrderReturn) []any {
	return []any{
		ret.ID, ret.OrderID, ret.BuyerID, ret.SellerID, ret.Reason, ret.RefundAmount, int32(ret.Status), ret.CreatedAt, ret.UpdatedAt,
		ret.AutoApproveAt, ret.AutoRefundAt, ret.StatusChangedAt, enumtext.Of(ret.ReasonCode), ret.GoodsAmount, ret.ShippingAmount, enumtext.Of(ret.Kind),
	}
}

func (r *PostgresReturnRepository) CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error) {
	PrepareReturn(&ret, r.autoApproveAfter)
	if _, err := r.pool.Exec(ctx, insertReturnSQL, insertReturnArgs(ret)...); err != nil {
		return OrderReturn{}, fmt.Errorf("insert return request: %w", err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) CreateReturnCapped(ctx context.Context, ret OrderReturn, now time.Time) (OrderReturn, error) {
	PrepareReturn(&ret, r.autoApproveAfter)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The order row lock serialises every capped create of this order, so the sum
	// below always sees the returns committed before it.
	var currency string
	var status int32
	var windowEndsAt, closedAt *time.Time
	var goodsLeft, shippingLeft int64
	if err := tx.QueryRow(ctx, `SELECT currency, status, return_window_ends_at, returns_closed_at, goods_paid - undone_goods, shipping_paid - undone_shipping
		FROM orders WHERE id = $1 FOR UPDATE`, ret.OrderID).Scan(&currency, &status, &windowEndsAt, &closedAt, &goodsLeft, &shippingLeft); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderReturn{}, ErrOrderNotFound
		}
		return OrderReturn{}, fmt.Errorf("lock order %q: %w", ret.OrderID, err)
	}
	if err := checkReturnable(OrderStatus(status), windowEndsAt, closedAt, now); err != nil {
		return OrderReturn{}, err
	}
	reservedGoods, reservedShipping, err := reservedAmounts(ctx, tx, ret.OrderID, "")
	if err != nil {
		return OrderReturn{}, err
	}
	amount, err := ReturnRemainder(ret.RefundAmount, goodsLeft+shippingLeft, reservedGoods+reservedShipping)
	if err != nil {
		return OrderReturn{}, err
	}
	ret.RefundAmount = amount
	ret.GoodsAmount, ret.ShippingAmount = SplitClaim(amount, goodsLeft-reservedGoods)
	if _, err := tx.Exec(ctx, insertReturnSQL, insertReturnArgs(ret)...); err != nil {
		return OrderReturn{}, fmt.Errorf("insert return request: %w", err)
	}
	if r.requestedOutbox != nil {
		row, err := r.requestedOutbox(ret, currency)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build return requested outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := r.enqueueChanged(ctx, tx, ret, ReturnStatusUnspecified, orderv1.UndoActor_UNDO_ACTOR_BUYER); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

// SplitClaim splits the amount of a claim into goods first, then shipping.
func SplitClaim(amount, goodsLeft int64) (goods, shipping int64) {
	goods = min(amount, max(0, goodsLeft))
	return goods, amount - goods
}

func (r *PostgresReturnRepository) GetReturn(ctx context.Context, id string) (OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns WHERE id = $1`
	var ret OrderReturn
	if err := scanReturn(r.pool.QueryRow(ctx, q, id), &ret); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return OrderReturn{}, ErrReturnNotFound
		}
		return OrderReturn{}, fmt.Errorf("get return %q: %w", id, err)
	}
	return r.withUndo(ctx, ret)
}

func (r *PostgresReturnRepository) GetReturnByOrderID(ctx context.Context, orderID string) (OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1`
	var ret OrderReturn
	if err := scanReturn(r.pool.QueryRow(ctx, q, orderID), &ret); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return OrderReturn{}, ErrReturnNotFound
		}
		return OrderReturn{}, fmt.Errorf("get return by order %q: %w", orderID, err)
	}
	return r.withUndo(ctx, ret)
}

func (r *PostgresReturnRepository) withUndo(ctx context.Context, ret OrderReturn) (OrderReturn, error) {
	one := []OrderReturn{ret}
	if err := attachUndos(ctx, r.pool, one); err != nil {
		return OrderReturn{}, err
	}
	return one[0], nil
}

func (r *PostgresReturnRepository) listReturns(ctx context.Context, q, arg, what string) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, q, arg)
	if err != nil {
		return nil, fmt.Errorf("list returns by %s %q: %w", what, arg, err)
	}
	defer rows.Close()

	var returns []OrderReturn
	for rows.Next() {
		var ret OrderReturn
		if err := scanReturn(rows, &ret); err != nil {
			return nil, err
		}
		returns = append(returns, ret)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return returns, attachUndos(ctx, r.pool, returns)
}

func (r *PostgresReturnRepository) ListReturnsByBuyer(ctx context.Context, buyerID string) ([]OrderReturn, error) {
	return r.listReturns(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE buyer_id = $1 ORDER BY created_at DESC`, buyerID, "buyer")
}

func (r *PostgresReturnRepository) ListReturnsBySeller(ctx context.Context, sellerID string) ([]OrderReturn, error) {
	return r.listReturns(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE seller_id = $1 ORDER BY created_at DESC`, sellerID, "seller")
}

func (r *PostgresReturnRepository) ListReturnsByOrder(ctx context.Context, orderID string) ([]OrderReturn, error) {
	return r.listReturns(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE order_id = $1 ORDER BY created_at DESC, id DESC`, orderID, "order")
}

func (r *PostgresReturnRepository) ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns
		WHERE status = $1 AND auto_approve_at IS NOT NULL AND auto_approve_at <= $2
		ORDER BY auto_approve_at, id LIMIT $3`
	return r.listDue(ctx, q, ReturnStatusPending, now, limit, "auto-approvable")
}

func (r *PostgresReturnRepository) ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns
		WHERE status = $1 AND auto_refund_at IS NOT NULL AND auto_refund_at <= $2
		ORDER BY auto_refund_at, id LIMIT $3`
	return r.listDue(ctx, q, ReturnStatusApproved, now, limit, "auto-refundable")
}

func (r *PostgresReturnRepository) listDue(ctx context.Context, q string, status ReturnStatus, now time.Time, limit int, what string) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, q, int32(status), now, limit)
	if err != nil {
		return nil, fmt.Errorf("list %s returns: %w", what, err)
	}
	defer rows.Close()
	var res []OrderReturn
	for rows.Next() {
		var ret OrderReturn
		if err := scanReturn(rows, &ret); err != nil {
			return nil, err
		}
		res = append(res, ret)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return res, attachUndos(ctx, r.pool, res)
}

const moveReturnSQL = `UPDATE order_returns SET status = $3, updated_at = now(), status_changed_at = now(),
		auto_refund_at = CASE WHEN $3 = 2 THEN now() + make_interval(secs => $4::float8) END
	WHERE id = $1 AND status = $2 RETURNING ` + returnColumns

func (r *PostgresReturnRepository) moveReturn(ctx context.Context, tx pgx.Tx, id string, from, to ReturnStatus) (OrderReturn, error) {
	var ret OrderReturn
	err := scanReturn(tx.QueryRow(ctx, moveReturnSQL, id, int32(from), int32(to), durSecs(r.autoRefundAfter)), &ret)
	return ret, err
}

func (r *PostgresReturnRepository) TransitionReturn(ctx context.Context, id string, from, to ReturnStatus, actor orderv1.UndoActor) (OrderReturn, error) {
	allowed := from == ReturnStatusPending && (to == ReturnStatusApproved || to == ReturnStatusRejected) ||
		from == ReturnStatusApproved && to == ReturnStatusRejected
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The status condition is decided by this UPDATE itself (row lock), never by
	// an earlier read: of concurrent transitions of one return, one wins.
	var ret OrderReturn
	err = pgx.ErrNoRows
	if allowed {
		ret, err = r.moveReturn(ctx, tx, id, from, to)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if qerr := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_returns WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return OrderReturn{}, fmt.Errorf("check return %q: %w", id, qerr)
			}
			if !exists {
				return OrderReturn{}, ErrReturnNotFound
			}
			return OrderReturn{}, ErrReturnStatusConflict
		}
		return OrderReturn{}, fmt.Errorf("transition return %q: %w", id, err)
	}
	if err := r.enqueueChanged(ctx, tx, ret, from, actor); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func lockReturnOrder(ctx context.Context, tx pgx.Tx, returnID string) (Order, error) {
	var o Order
	err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders
		WHERE id = (SELECT order_id FROM order_returns WHERE id = $1) FOR UPDATE`, returnID), &o)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrReturnNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("lock order of return %q: %w", returnID, err)
	}
	if o.Items, err = loadOrderItems(ctx, tx, o.ID); err != nil {
		return Order{}, fmt.Errorf("load items of order %q: %w", o.ID, err)
	}
	return o, nil
}

func lockReturn(ctx context.Context, tx pgx.Tx, id string) (OrderReturn, error) {
	var ret OrderReturn
	err := scanReturn(tx.QueryRow(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE id = $1 FOR UPDATE`, id), &ret)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrderReturn{}, ErrReturnNotFound
	}
	if err != nil {
		return OrderReturn{}, fmt.Errorf("lock return %q: %w", id, err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) RefundReturn(ctx context.Context, id string, actor orderv1.UndoActor) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := lockReturnOrder(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, err
	}
	ret, err := lockReturn(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, err
	}
	if ret.Status != ReturnStatusApproved {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	if ret, err = r.decideRefund(ctx, tx, o, ret, actor); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) RuleReturn(ctx context.Context, id string) (OrderReturn, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := lockReturnOrder(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, false, err
	}
	ret, err := lockReturn(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, false, err
	}
	switch ret.Status {
	case ReturnStatusRefundDecided:
		return ret, false, nil
	case ReturnStatusRejected:
		reservedGoods, reservedShipping, err := reservedAmounts(ctx, tx, o.ID, id)
		if err != nil {
			return OrderReturn{}, false, err
		}
		goodsLeft := o.GoodsPaid - o.UndoneGoods
		left := goodsLeft + o.ShippingPaid - o.UndoneShipping
		if _, err := ReturnRemainder(0, left, reservedGoods+reservedShipping); err != nil {
			return OrderReturn{}, false, err
		}
		ret.GoodsAmount, ret.ShippingAmount = SplitClaim(ret.RefundAmount, goodsLeft-reservedGoods)
		if _, err := tx.Exec(ctx, `UPDATE order_returns SET goods_amount = $2, shipping_amount = $3 WHERE id = $1`, id, ret.GoodsAmount, ret.ShippingAmount); err != nil {
			return OrderReturn{}, false, fmt.Errorf("split return %q: %w", id, err)
		}
	}
	if ret, err = r.decideRefund(ctx, tx, o, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE); err != nil {
		return OrderReturn{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, false, fmt.Errorf("commit tx: %w", err)
	}
	return ret, true, nil
}

// decideRefund runs under the locks of the order row and of the return row.
func (r *PostgresReturnRepository) decideRefund(ctx context.Context, tx pgx.Tx, o Order, before OrderReturn, actor orderv1.UndoActor) (OrderReturn, error) {
	ret, err := r.moveReturn(ctx, tx, before.ID, before.Status, ReturnStatusRefundDecided)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("decide return %q: %w", before.ID, err)
	}
	d, err := undoWriter{r.outbox, r.undoOutbox}.decideUndo(ctx, tx, o, UndoAsk{Actor: actor, Return: &before})
	if err != nil {
		return OrderReturn{}, err
	}
	ret.Undo = &d.Undo
	if err := r.enqueueRefunded(ctx, tx, o, ret); err != nil {
		return OrderReturn{}, err
	}
	if r.reversedOutbox != nil && d.Undo.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && d.Undo.Xu+d.Undo.Voucher > 0 {
		row, err := r.reversedOutbox(ret, o.Currency)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build platform share reversed outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	if r.listingSalesOutbox != nil && d.Undo.AllGoodsUndone {
		if err := r.reverseSales(ctx, tx, o); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := r.enqueueChanged(ctx, tx, ret, before.Status, actor); err != nil {
		return OrderReturn{}, err
	}
	return ret, nil
}

func (r *PostgresReturnRepository) enqueueChanged(ctx context.Context, tx pgx.Tx, ret OrderReturn, previous ReturnStatus, actor orderv1.UndoActor) error {
	if r.changedOutbox == nil {
		return nil
	}
	row, err := r.changedOutbox(ret, previous, actor)
	if err != nil {
		return fmt.Errorf("build return changed outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}

// reverseSales takes the sales of an order whose goods are all undone off the sold count.
func (r *PostgresReturnRepository) reverseSales(ctx context.Context, tx pgx.Tx, o Order) error {
	if o.PaidAt == nil {
		if err := excludeUncountedSales(ctx, tx, o.ID); err != nil {
			return err
		}
	}
	return reverseOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID)
}

func (r *PostgresReturnRepository) enqueueRefunded(ctx context.Context, tx pgx.Tx, o Order, ret OrderReturn) error {
	if r.refundedOutbox == nil || o.PaidAt == nil {
		return nil
	}
	row, err := r.refundedOutbox(ReturnRefund{
		Return:             ret,
		Currency:           o.Currency,
		PaidAt:             *o.PaidAt,
		Items:              o.Items,
		GoodsAmount:        o.GoodsAmount(),
		CumulativeRefunded: o.UndoneGoods + o.UndoneShipping + ret.Undo.Value,
		OrderTotal:         o.TotalAmount,
		OrderXu:            o.XuAmount,
	})
	if err != nil {
		return fmt.Errorf("build return refunded outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}
