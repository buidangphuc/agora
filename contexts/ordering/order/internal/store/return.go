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
	ErrNoReturnableRemainder  = errors.New("order has no returnable amount left")
	ErrReturnEndingNotAllowed = errors.New("return ending does not match how the order was paid")
	ErrOrderNotReturnable     = errors.New("order is not in a returnable status")
	ErrReturnWindowClosed     = errors.New("return window closed")
)

type ReturnStatus int32

const (
	ReturnStatusUnspecified    ReturnStatus = 0
	ReturnStatusPending        ReturnStatus = 1
	ReturnStatusApproved       ReturnStatus = 2
	ReturnStatusRejected       ReturnStatus = 3
	ReturnStatusRefunded       ReturnStatus = 4
	ReturnStatusSettledOutside ReturnStatus = 5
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

	CashPart     int64
	XuPart       int64
	VoucherPart  int64
	ValuedAt     *time.Time
	XuReturnOwed bool
}

type ReturnRepository interface {
	// CreateReturn inserts a return without the per-order cap (fixtures only; the
	// service uses CreateReturnCapped).
	CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error)
	// CreateReturnCapped inserts ret only if its RefundAmount fits the order's
	// returnable remainder: orderTotal minus the order's direct refunds and the refund
	// amounts of its returns that are not REJECTED. A RefundAmount <= 0 means "the remainder".
	// The check and the insert are serialised per order (the order row is locked
	// FOR UPDATE in Postgres, the repository mutex in memory). It returns
	// ErrReturnExceedsRemainder, ErrNoReturnableRemainder or ErrOrderNotFound.
	// orderTotal is the order's value, money plus xu, which never changes after placement.
	CreateReturnCapped(ctx context.Context, ret OrderReturn, orderTotal int64, now time.Time) (OrderReturn, error)
	ListClosableOrders(ctx context.Context, now time.Time, limit int) ([]string, error)
	CloseReturns(ctx context.Context, orderID string, now time.Time) (bool, error)
	GetReturn(ctx context.Context, id string) (OrderReturn, error)
	GetReturnByOrderID(ctx context.Context, orderID string) (OrderReturn, error)
	ListReturnsByBuyer(ctx context.Context, buyerID string) ([]OrderReturn, error)
	ListReturnsBySeller(ctx context.Context, sellerID string) ([]OrderReturn, error)
	// ListReturnsByOrder lists all returns of an order, newest first.
	ListReturnsByOrder(ctx context.Context, orderID string) ([]OrderReturn, error)
	// TransitionReturn is the only return status write: a compare-and-set that
	// moves the return from `from` to `to` only if its status at the moment of the
	// write is `from`. It returns ErrReturnNotFound or ErrReturnStatusConflict
	// otherwise. A won APPROVED -> REFUNDED writes the ReturnRefunded outbox row
	// (WithReturnOutbox) in the same transaction; nothing else writes one.
	TransitionReturn(ctx context.Context, id string, from, to ReturnStatus) (OrderReturn, error)
	ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	CodReturnRepository
}

// ReturnRefund is a return that has just won APPROVED -> REFUNDED, with the sale it
// refunds. Return is the row the compare-and-set returned (its RefundAmount is the
// stored amount and its UpdatedAt the transition time). GoodsAmount is what the buyer
// paid in money and xu without shipping; CumulativeRefunded sums the order's refunded returns, this
// one included, and its direct refunds.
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

// ReturnRepoOption customizes a return repository.
type ReturnRepoOption func(*returnRepoConfig)

type returnRepoConfig struct {
	closedOutbox       ReturnsClosedOutboxBuilder
	refundedOutbox     RefundOutboxBuilder
	requestedOutbox    ReturnOutboxBuilder
	settledOutbox      ReturnOutboxBuilder
	reversedOutbox     ReturnOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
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

// WithReturnOutbox makes every won APPROVED -> REFUNDED transition write an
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
	newReturnColumns = `id, order_id, buyer_id, seller_id, reason, refund_amount, status, created_at, updated_at, auto_approve_at, auto_refund_at, status_changed_at`
	returnColumns    = newReturnColumns + `, cash_part, xu_part, voucher_part, valued_at, xu_return_owed`
)

func scanReturn(row pgx.Row, r *OrderReturn) error {
	var statusInt int32
	if err := row.Scan(&r.ID, &r.OrderID, &r.BuyerID, &r.SellerID, &r.Reason, &r.RefundAmount, &statusInt, &r.CreatedAt, &r.UpdatedAt, &r.AutoApproveAt, &r.AutoRefundAt, &r.StatusChangedAt,
		&r.CashPart, &r.XuPart, &r.VoucherPart, &r.ValuedAt, &r.XuReturnOwed); err != nil {
		return err
	}
	r.Status = ReturnStatus(statusInt)
	return nil
}

func PrepareReturn(ret *OrderReturn, autoApproveAfter time.Duration) {
	if ret.ID == "" {
		ret.ID = uuid.NewString()
	}
	if ret.Status == 0 {
		ret.Status = ReturnStatusPending
	}
	ret.CreatedAt = time.Now()
	ret.UpdatedAt = ret.CreatedAt
	ret.StatusChangedAt = ret.CreatedAt
	ret.AutoApproveAt = stampAfter(ret.CreatedAt, autoApproveAfter)
}

const insertReturnSQL = `INSERT INTO order_returns (` + newReturnColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

func (r *PostgresReturnRepository) CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error) {
	PrepareReturn(&ret, r.autoApproveAfter)
	if _, err := r.pool.Exec(ctx, insertReturnSQL, ret.ID, ret.OrderID, ret.BuyerID, ret.SellerID, ret.Reason, ret.RefundAmount, int32(ret.Status), ret.CreatedAt, ret.UpdatedAt, ret.AutoApproveAt, ret.AutoRefundAt, ret.StatusChangedAt); err != nil {
		return OrderReturn{}, fmt.Errorf("insert return request: %w", err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) CreateReturnCapped(ctx context.Context, ret OrderReturn, orderTotal int64, now time.Time) (OrderReturn, error) {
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
	if err := tx.QueryRow(ctx, `SELECT currency, status, return_window_ends_at, returns_closed_at FROM orders WHERE id = $1 FOR UPDATE`, ret.OrderID).Scan(&currency, &status, &windowEndsAt, &closedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderReturn{}, ErrOrderNotFound
		}
		return OrderReturn{}, fmt.Errorf("lock order %q: %w", ret.OrderID, err)
	}
	if err := checkReturnable(OrderStatus(status), windowEndsAt, closedAt, now); err != nil {
		return OrderReturn{}, err
	}
	taken, err := takenAmount(ctx, tx, ret.OrderID)
	if err != nil {
		return OrderReturn{}, err
	}
	amount, err := ReturnRemainder(ret.RefundAmount, orderTotal, taken)
	if err != nil {
		return OrderReturn{}, err
	}
	ret.RefundAmount = amount
	if _, err := tx.Exec(ctx, insertReturnSQL, ret.ID, ret.OrderID, ret.BuyerID, ret.SellerID, ret.Reason, ret.RefundAmount, int32(ret.Status), ret.CreatedAt, ret.UpdatedAt, ret.AutoApproveAt, ret.AutoRefundAt, ret.StatusChangedAt); err != nil {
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
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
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
	return ret, nil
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
	return ret, nil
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
	return returns, rows.Err()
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
		  AND EXISTS (SELECT 1 FROM orders o WHERE o.id = order_returns.order_id AND o.paid_at IS NOT NULL)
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
	return res, rows.Err()
}

const moveReturnSQL = `UPDATE order_returns SET status = $3, updated_at = now(), status_changed_at = now(),
		auto_refund_at = CASE WHEN $3 = 2 THEN (
			SELECT now() + make_interval(secs => $4::float8) FROM orders o
			WHERE o.id = order_returns.order_id AND o.paid_at IS NOT NULL) END
	WHERE id = $1 AND status = $2 AND ($3 <> 3 OR valued_at IS NULL) RETURNING ` + returnColumns

func (r *PostgresReturnRepository) moveReturn(ctx context.Context, tx pgx.Tx, id string, from, to ReturnStatus) (OrderReturn, error) {
	var ret OrderReturn
	err := scanReturn(tx.QueryRow(ctx, moveReturnSQL, id, int32(from), int32(to), durSecs(r.autoRefundAfter)), &ret)
	return ret, err
}

func (r *PostgresReturnRepository) TransitionReturn(ctx context.Context, id string, from, to ReturnStatus) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	refunding := from == ReturnStatusApproved && to == ReturnStatusRefunded
	var sale returnedSale
	ending := to == ReturnStatusRefunded || to == ReturnStatusSettledOutside
	if to == ReturnStatusSettledOutside && r.codFlagRule.enabled() {
		if err := lockSellerOfReturn(ctx, tx, id); err != nil {
			return OrderReturn{}, err
		}
	}
	if ending {
		var found bool
		if sale, found, err = lockReturnOrder(ctx, tx, id); err != nil {
			return OrderReturn{}, err
		}
		if found && (sale.paidAt != nil) != (to == ReturnStatusRefunded) {
			return OrderReturn{}, ErrReturnEndingNotAllowed
		}
	}

	// The status condition is decided by this UPDATE itself (row lock), never by
	// an earlier read: of concurrent transitions of one return, one wins.
	ret, err := r.moveReturn(ctx, tx, id, from, to)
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

	if to == ReturnStatusSettledOutside {
		if ret, err = r.valueReturn(ctx, tx, ret, sale); err != nil {
			return OrderReturn{}, err
		}
	}

	var refunded int64
	if ending {
		returned, err := settledReturns(ctx, tx, ret.OrderID)
		if err != nil {
			return OrderReturn{}, err
		}
		refunded = returned + sale.directRefunded
	}

	// Domain fact (ADR-0013): ReturnRefunded commits or rolls back with the won
	// APPROVED -> REFUNDED compare-and-set, so it is written once per return.
	if refunding && r.refundedOutbox != nil {
		if err := r.enqueueRefunded(ctx, tx, ret, sale, refunded); err != nil {
			return OrderReturn{}, err
		}
	}
	if to == ReturnStatusSettledOutside {
		if err := r.afterSettledOutside(ctx, tx, ret, sale.currency); err != nil {
			return OrderReturn{}, err
		}
	}
	if ending && r.listingSalesOutbox != nil {
		if refunded >= sale.goods {
			if to == ReturnStatusSettledOutside {
				if err := excludeUncountedSales(ctx, tx, ret.OrderID); err != nil {
					return OrderReturn{}, err
				}
			}
			if err := reverseOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, ret.OrderID); err != nil {
				return OrderReturn{}, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) afterSettledOutside(ctx context.Context, tx pgx.Tx, ret OrderReturn, currency string) error {
	if r.settledOutbox != nil {
		row, err := r.settledOutbox(ret, currency)
		if err != nil {
			return fmt.Errorf("build return settled outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return err
		}
	}
	if !r.codFlagRule.enabled() {
		return nil
	}
	return r.codFlagRule.raise(ctx, tx, ret.SellerID)
}

func (r *PostgresReturnRepository) enqueueRefunded(ctx context.Context, tx pgx.Tx, ret OrderReturn, sale returnedSale, refunded int64) error {
	if sale.paidAt == nil {
		return fmt.Errorf("sale of return %q: %w", ret.ID, ErrOrderNotFound)
	}
	items, err := loadOrderItems(ctx, tx, ret.OrderID)
	if err != nil {
		return fmt.Errorf("load items of order %q: %w", ret.OrderID, err)
	}
	row, err := r.refundedOutbox(ReturnRefund{
		Return:             ret,
		Currency:           sale.currency,
		PaidAt:             *sale.paidAt,
		Items:              items,
		GoodsAmount:        sale.goods,
		CumulativeRefunded: refunded,
		OrderTotal:         sale.total,
		OrderXu:            sale.xu,
	})
	if err != nil {
		return fmt.Errorf("build return refunded outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}

type returnedSale struct {
	total, xu      int64
	platform       int64
	goods          int64
	directRefunded int64
	currency       string
	paidAt         *time.Time
}

func lockReturnOrder(ctx context.Context, tx pgx.Tx, returnID string) (sale returnedSale, found bool, err error) {
	var shipping int64
	err = tx.QueryRow(ctx, `SELECT total_amount, xu_amount, platform_discount_amount, shipping_fee, direct_refunded_amount, currency, paid_at FROM orders
		WHERE id = (SELECT order_id FROM order_returns WHERE id = $1) FOR UPDATE`, returnID).Scan(&sale.total, &sale.xu, &sale.platform, &shipping, &sale.directRefunded, &sale.currency, &sale.paidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return returnedSale{}, false, nil
	}
	if err != nil {
		return returnedSale{}, false, fmt.Errorf("lock order of return %q: %w", returnID, err)
	}
	sale.goods = goodsAmount(sale.total+sale.xu, shipping)
	return sale, true, nil
}

func (r *PostgresReturnRepository) ReapproveReturn(ctx context.Context, id string, orderTotal int64) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orderID string
	if err := tx.QueryRow(ctx, `SELECT order_id FROM order_returns WHERE id = $1`, id).Scan(&orderID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderReturn{}, ErrReturnNotFound
		}
		return OrderReturn{}, fmt.Errorf("read return %q: %w", id, err)
	}
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderReturn{}, ErrOrderNotFound
		}
		return OrderReturn{}, fmt.Errorf("lock order %q: %w", orderID, err)
	}
	var amount int64
	var status int32
	if err := tx.QueryRow(ctx, `SELECT refund_amount, status FROM order_returns WHERE id = $1`, id).Scan(&amount, &status); err != nil {
		return OrderReturn{}, fmt.Errorf("read return %q: %w", id, err)
	}
	if ReturnStatus(status) != ReturnStatusRejected {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	taken, err := takenAmount(ctx, tx, orderID)
	if err != nil {
		return OrderReturn{}, err
	}
	if _, err := ReturnRemainder(amount, orderTotal, taken); err != nil {
		return OrderReturn{}, err
	}
	ret, err := r.moveReturn(ctx, tx, id, ReturnStatusRejected, ReturnStatusApproved)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return OrderReturn{}, ErrReturnStatusConflict
		}
		return OrderReturn{}, fmt.Errorf("reapprove return %q: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}
