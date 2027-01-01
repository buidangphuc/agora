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
	ErrOrderCancelled       = errors.New("the order of the return is cancelled")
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
	ReturnStatusClosed        ReturnStatus = 7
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
	RejectReason   orderv1.ReturnRejectReason
	Lines          []ClaimLine
	RequestKey     string
	Disputed       bool
	Holds          Holds

	DisputeAgainUntil *time.Time
}

type ClaimLine struct {
	ItemID   string
	Quantity int32
}

type ReturnRepository interface {
	// CreateReturn inserts a return without the per-order cap (fixtures only; the
	// service uses CreateReturnCapped).
	CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error)
	CreateReturnCapped(ctx context.Context, ret OrderReturn, now time.Time) (OrderReturn, error)
	ListClosableOrders(ctx context.Context, now time.Time, limit int) ([]string, error)
	ListClosableCancelledOrders(ctx context.Context, limit int) ([]string, error)
	// OrderCancelledOf tells whether the order of the return is cancelled.
	OrderCancelledOf(ctx context.Context, returnID string) (bool, error)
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
	TransitionReturn(ctx context.Context, id string, from, to ReturnStatus, by By, opts ...TransitionOption) (OrderReturn, error)
	// RefundReturn decides the refund of an APPROVED return, with its undo and events.
	RefundReturn(ctx context.Context, id string, by By) (OrderReturn, error)
	// RefundGoodwill gives money of an order back without a request, as one undo under the lock of the order row. A
	// repeated refund id answers the stored undo.
	RefundGoodwill(ctx context.Context, orderID string, by By, g Goodwill, now time.Time) (Undo, error)
	ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error)
	CodReturnRepository
	GoodsBackRepository
	DisputeHoldRepository
}

// ReturnOutboxBuilder turns a created return into the outbox row to persist with it;
// currency is the order's currency.
type ReturnOutboxBuilder func(ret OrderReturn, currency string) (outbox.Row, error)

// ReturnChange is a status that a return got. Refund is what the refund would give now; it is set for an approval only.
type ReturnChange struct {
	Return   OrderReturn
	Previous ReturnStatus
	Order    Order
	By       By
	Refund   *Undo

	WasDisputed bool
	DisputeID   string
	At          time.Time
}

// ReturnChangedOutboxBuilder turns a return that got a status into the outbox row to persist with it.
type ReturnChangedOutboxBuilder func(ReturnChange) (outbox.Row, error)

type TransitionOption func(*transitionConfig)

type transitionConfig struct{ reject orderv1.ReturnRejectReason }

func WithRejectReason(r orderv1.ReturnRejectReason) TransitionOption {
	return func(c *transitionConfig) { c.reject = r }
}

func ResolveRejectReason(opts ...TransitionOption) orderv1.ReturnRejectReason {
	var c transitionConfig
	for _, o := range opts {
		o(&c)
	}
	return c.reject
}

// WithReturnChangedOutbox makes every status that a return gets write the row built by b in the same transaction.
func WithReturnChangedOutbox(b ReturnChangedOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.changedOutbox = b }
}

// WithUndoProgressedOutbox makes every change of stage of a cash undo write the row built by b in the same transaction.
func WithUndoProgressedOutbox(b StageOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.progressedOutbox = b }
}

// ReturnRepoOption customizes a return repository.
type ReturnRepoOption func(*returnRepoConfig)

type returnRepoConfig struct {
	closedOutbox       ReturnsClosedOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	undoOutbox         UndoOutboxBuilder
	changedOutbox      ReturnChangedOutboxBuilder
	progressedOutbox   StageOutboxBuilder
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

func checkReturnable(status OrderStatus, windowEndsAt, closedAt, deliveredAt *time.Time, now time.Time) error {
	switch {
	case closedAt != nil:
		return ErrReturnWindowClosed
	case status != OrderStatusShipped && status != OrderStatusCompleted:
		return ErrOrderNotReturnable
	case deliveredAt == nil:
		return ErrOrderNotDelivered
	case status == OrderStatusCompleted && windowEndsAt != nil && !now.Before(*windowEndsAt):
		return ErrReturnWindowClosed
	}
	return nil
}

func CheckReturnable(o Order, now time.Time) error {
	return checkReturnable(o.Status, o.ReturnWindowEndsAt, nil, o.DeliveredAt, now)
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
	insertedReturnColumns = `id, order_id, buyer_id, seller_id, reason, refund_amount, status, created_at, updated_at, auto_approve_at, auto_refund_at, status_changed_at, reason_code, goods_amount, shipping_amount, kind, reject_code, request_key`
	returnColumns         = insertedReturnColumns + `, dispute_again_until`
)

func scanReturn(row pgx.Row, r *OrderReturn) error {
	var statusInt int32
	var code, kind, reject string
	if err := row.Scan(&r.ID, &r.OrderID, &r.BuyerID, &r.SellerID, &r.Reason, &r.RefundAmount, &statusInt, &r.CreatedAt, &r.UpdatedAt, &r.AutoApproveAt, &r.AutoRefundAt, &r.StatusChangedAt,
		&code, &r.GoodsAmount, &r.ShippingAmount, &kind, &reject, &r.RequestKey, &r.DisputeAgainUntil); err != nil {
		return err
	}
	r.ReasonCode, _ = enumtext.Parse[orderv1.ReturnReason](code)
	r.Status = ReturnStatus(statusInt)
	r.Kind, _ = enumtext.Parse[orderv1.ReturnKind](kind)
	r.RejectReason, _ = enumtext.Parse[orderv1.ReturnRejectReason](reject)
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
		ret.Kind = orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY
		if len(ret.Lines) > 0 {
			ret.Kind = orderv1.ReturnKind_RETURN_KIND_GOODS
		}
	}
	ret.CreatedAt = time.Now()
	ret.UpdatedAt = ret.CreatedAt
	ret.StatusChangedAt = ret.CreatedAt
	ret.AutoApproveAt = stampAfter(ret.CreatedAt, autoApproveAfter)
	if ret.GoodsAmount+ret.ShippingAmount != ret.RefundAmount {
		ret.GoodsAmount, ret.ShippingAmount = ret.RefundAmount, 0
	}
}

const insertReturnSQL = `INSERT INTO order_returns (` + insertedReturnColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`

func insertReturnArgs(ret OrderReturn) []any {
	return []any{
		ret.ID, ret.OrderID, ret.BuyerID, ret.SellerID, ret.Reason, ret.RefundAmount, int32(ret.Status), ret.CreatedAt, ret.UpdatedAt,
		ret.AutoApproveAt, ret.AutoRefundAt, ret.StatusChangedAt, enumtext.Of(ret.ReasonCode), ret.GoodsAmount, ret.ShippingAmount, enumtext.Of(ret.Kind), enumtext.Of(ret.RejectReason), ret.RequestKey,
	}
}

func (r *PostgresReturnRepository) CreateReturn(ctx context.Context, ret OrderReturn) (OrderReturn, error) {
	PrepareReturn(&ret, r.autoApproveAfter)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := insertReturn(ctx, tx, ret); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func insertReturn(ctx context.Context, tx pgx.Tx, ret OrderReturn) error {
	if _, err := tx.Exec(ctx, insertReturnSQL, insertReturnArgs(ret)...); err != nil {
		return fmt.Errorf("insert return request: %w", err)
	}
	for _, line := range ret.Lines {
		if _, err := tx.Exec(ctx, `INSERT INTO order_return_lines (return_id, order_item_id, quantity) VALUES ($1, $2, $3)`,
			ret.ID, line.ItemID, line.Quantity); err != nil {
			return fmt.Errorf("insert the lines of return %q: %w", ret.ID, err)
		}
	}
	return nil
}

func (r *PostgresReturnRepository) CreateReturnCapped(ctx context.Context, ret OrderReturn, now time.Time) (OrderReturn, error) {
	ask := AskOfClaim(ret)
	if err := ask.CheckContent(); err != nil {
		return OrderReturn{}, err
	}
	PrepareReturn(&ret, r.autoApproveAfter)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var o Order
	if err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, ret.OrderID), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderReturn{}, ErrOrderNotFound
		}
		return OrderReturn{}, fmt.Errorf("lock order %q: %w", ret.OrderID, err)
	}
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return OrderReturn{}, err
	}
	if made, ok, err := in.Repeated(ask); ok || err != nil {
		return made, err
	}
	claim, err := PlanClaim(in, ask, now)
	if err != nil {
		return OrderReturn{}, err
	}
	ret.RefundAmount, ret.GoodsAmount, ret.ShippingAmount, ret.Lines = claim.RefundAmount, claim.GoodsAmount, claim.ShippingAmount, claim.Lines
	if err := insertReturn(ctx, tx, ret); err != nil {
		return OrderReturn{}, err
	}
	if err := r.enqueueChanged(ctx, tx, ReturnChange{Return: ret, Order: o, By: By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER, ID: ret.BuyerID}}); err != nil {
		return OrderReturn{}, err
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
		  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = order_returns.order_id AND o.status = $4)
		ORDER BY auto_approve_at, id LIMIT $3`
	return r.listDue(ctx, q, ReturnStatusPending, now, limit, "auto-approvable")
}

func (r *PostgresReturnRepository) ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns
		WHERE status = $1 AND auto_refund_at IS NOT NULL AND auto_refund_at <= $2
		  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = order_returns.order_id AND o.status = $4)
		ORDER BY auto_refund_at, id LIMIT $3`
	return r.listDue(ctx, q, ReturnStatusApproved, now, limit, "auto-refundable")
}

func (r *PostgresReturnRepository) listDue(ctx context.Context, q string, status ReturnStatus, now time.Time, limit int, what string) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, q, int32(status), now, limit, int32(OrderStatusCancelled))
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

var moveReturnSQL = fmt.Sprintf(`UPDATE order_returns SET status = $3, updated_at = now(), status_changed_at = now(),
		auto_refund_at = CASE WHEN $3 = %[1]d THEN now() + make_interval(secs => $4::float8) END,
		reject_code = CASE WHEN $3 = %[2]d THEN $5::text ELSE reject_code END
	WHERE id = $1 AND status = $2 RETURNING `, ReturnStatusApproved, ReturnStatusRejected) + returnColumns

func (r *PostgresReturnRepository) moveReturn(ctx context.Context, tx pgx.Tx, id string, from, to ReturnStatus, reject orderv1.ReturnRejectReason) (OrderReturn, error) {
	var ret OrderReturn
	err := scanReturn(tx.QueryRow(ctx, moveReturnSQL, id, int32(from), int32(to), durSecs(r.autoRefundAfter), enumtext.Of(reject)), &ret)
	return ret, err
}

func (r *PostgresReturnRepository) TransitionReturn(ctx context.Context, id string, from, to ReturnStatus, by By, opts ...TransitionOption) (OrderReturn, error) {
	allowed := to != ReturnStatusRefundDecided && ReturnMayMove(from, to, MoverSeller)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The status condition is decided by this UPDATE itself (row lock), never by
	// an earlier read: of concurrent transitions of one return, one wins.
	var ret OrderReturn
	var o Order
	if to == ReturnStatusApproved || to == ReturnStatusRejected {
		if o, err = lockReturnOrder(ctx, tx, id); err != nil {
			return OrderReturn{}, err
		}
		if to == ReturnStatusApproved && o.Status == OrderStatusCancelled {
			return OrderReturn{}, ErrOrderCancelled
		}
	}
	if allowed && to == ReturnStatusRejected {
		in, err := readUndoInput(ctx, tx, o)
		if err != nil {
			return OrderReturn{}, err
		}
		if err := extendDisputes(ctx, tx, in, id); err != nil {
			return OrderReturn{}, err
		}
	}
	err = pgx.ErrNoRows
	if allowed {
		ret, err = r.moveReturn(ctx, tx, id, from, to, ResolveRejectReason(opts...))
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
	change := ReturnChange{Return: ret, Previous: from, Order: o, By: by}
	if to == ReturnStatusApproved {
		if change.Refund, err = plannedRefund(ctx, tx, o, ret); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := r.enqueueChanged(ctx, tx, change); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func plannedRefund(ctx context.Context, tx pgx.Tx, o Order, ret OrderReturn) (*Undo, error) {
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return nil, err
	}
	claim := in.Claim(ret.ID)
	if claim == nil {
		return nil, ErrReturnNotFound
	}
	award := FullAward(in, *claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	d, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim, Award: &award})
	if err != nil {
		return nil, err
	}
	return &d.Undo, nil
}

func (r *PostgresReturnRepository) OrderCancelledOf(ctx context.Context, returnID string) (bool, error) {
	var cancelled bool
	err := r.pool.QueryRow(ctx, `SELECT o.status = $2 FROM order_returns r JOIN orders o ON o.id = r.order_id WHERE r.id = $1`, returnID, int32(OrderStatusCancelled)).Scan(&cancelled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrReturnNotFound
	}
	if err != nil {
		return false, fmt.Errorf("read the order of return %q: %w", returnID, err)
	}
	return cancelled, nil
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

func (r *PostgresReturnRepository) RefundReturn(ctx context.Context, id string, by By) (OrderReturn, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := lockReturnOrder(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, err
	}
	if o.Status == OrderStatusCancelled {
		return OrderReturn{}, ErrOrderCancelled
	}
	ret, err := lockReturn(ctx, tx, id)
	if err != nil {
		return OrderReturn{}, err
	}
	if ret.Status != ReturnStatusApproved {
		return OrderReturn{}, ErrReturnStatusConflict
	}
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return OrderReturn{}, err
	}
	claim := in.Claim(id)
	if claim == nil {
		return OrderReturn{}, ErrReturnNotFound
	}
	d := RefundDecision{Order: o, Claim: *claim, By: by, Award: FullAward(in, *claim, by.Role)}
	if ret, err = r.decideRefund(ctx, tx, d); err != nil {
		return OrderReturn{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, fmt.Errorf("commit tx: %w", err)
	}
	return ret, nil
}

func (r *PostgresReturnRepository) RuleReturn(ctx context.Context, ruling Ruling, _ time.Time) (OrderReturn, bool, error) {
	if ruling.End != HoldRuledForBuyer {
		return OrderReturn{}, false, nil
	}
	id := ruling.ReturnID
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
	if ret.Status == ReturnStatusRefundDecided {
		return ret, false, nil
	}
	if o.Status == OrderStatusCancelled {
		return OrderReturn{}, false, ErrOrderCancelled
	}
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return OrderReturn{}, false, err
	}
	claim := in.Claim(id)
	if claim == nil {
		return OrderReturn{}, false, ErrReturnNotFound
	}
	d := RefundDecision{Order: o, Claim: *claim, By: By{Role: orderv1.UndoActor_UNDO_ACTOR_DISPUTE}}
	if claim.Status == ReturnStatusRejected {
		if d.Award, err = PlanRuling(in, *claim); err != nil {
			return OrderReturn{}, false, err
		}
	} else {
		d.Award = FullAward(in, *claim, d.By.Role)
	}
	if ret, err = r.decideRefund(ctx, tx, d); err != nil {
		return OrderReturn{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderReturn{}, false, fmt.Errorf("commit tx: %w", err)
	}
	return ret, true, nil
}

type RefundDecision struct {
	Order Order
	Claim OrderReturn
	By    By
	Award ClaimAward
}

// decideRefund runs under the locks of the order row and of the return row.
func (r *PostgresReturnRepository) decideRefund(ctx context.Context, tx pgx.Tx, dec RefundDecision) (OrderReturn, error) {
	o, before, by := dec.Order, dec.Claim, dec.By
	in, err := readUndoInput(ctx, tx, o)
	if err != nil {
		return OrderReturn{}, err
	}
	planned, err := PlanDecision(in, UndoAsk{Actor: by.Role, ByID: by.ID, Return: &before, Award: &dec.Award})
	if err != nil {
		return OrderReturn{}, err
	}
	ret, err := r.moveReturn(ctx, tx, before.ID, before.Status, ReturnStatusRefundDecided, orderv1.ReturnRejectReason_RETURN_REJECT_REASON_UNSPECIFIED)
	if err != nil {
		return OrderReturn{}, fmt.Errorf("decide return %q: %w", before.ID, err)
	}
	d, err := undoWriter{r.outbox, r.undoOutbox}.writeUndo(ctx, tx, planned)
	if err != nil {
		return OrderReturn{}, err
	}
	ret.Undo, ret.Lines = &d.Undo, before.Lines
	if r.listingSalesOutbox != nil && d.Undo.AllGoodsUndone {
		if err := r.reverseSales(ctx, tx, o); err != nil {
			return OrderReturn{}, err
		}
	}
	if err := r.enqueueChanged(ctx, tx, ReturnChange{Return: ret, Previous: before.Status, Order: o, By: by}); err != nil {
		return OrderReturn{}, err
	}
	return ret, nil
}

func (r *PostgresReturnRepository) enqueueChanged(ctx context.Context, tx pgx.Tx, change ReturnChange) error {
	if r.changedOutbox == nil {
		return nil
	}
	if change.Return.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS {
		if len(change.Order.Items) == 0 {
			items, err := loadOrderItems(ctx, tx, change.Order.ID)
			if err != nil {
				return fmt.Errorf("read the items of order %q: %w", change.Order.ID, err)
			}
			change.Order.Items = items
		}
		if len(change.Return.Lines) == 0 {
			lines, err := readClaimLines(ctx, tx, `r.id = $1`, change.Return.ID)
			if err != nil {
				return fmt.Errorf("read the lines of return %q: %w", change.Return.ID, err)
			}
			change.Return.Lines = lines[change.Return.ID]
		}
	}
	row, err := r.changedOutbox(change)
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
