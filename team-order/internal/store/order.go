package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	paymentv1 "github.com/buidangphuc/team-order/generated/platform/payment/v1"
)

var ErrOrderNotFound = errors.New("order not found")

// ErrStatusConflict is returned by UpdateOrderStatusFrom when the order exists but
// is no longer in one of the allowed source statuses at the moment of the write.
var ErrStatusConflict = errors.New("order status changed concurrently")

type OrderStatus int32

const (
	OrderStatusUnspecified OrderStatus = 0
	OrderStatusPending     OrderStatus = 1
	OrderStatusPaid        OrderStatus = 2
	OrderStatusShipped     OrderStatus = 3
	OrderStatusCompleted   OrderStatus = 4
	OrderStatusCancelled   OrderStatus = 5
)

type Address struct {
	ID            string `json:"id"`
	UserID        string `json:"user_id"`
	RecipientName string `json:"recipient_name"`
	Phone         string `json:"phone"`
	Street        string `json:"street"`
	Ward          string `json:"ward"`
	District      string `json:"district"`
	City          string `json:"city"`
	IsDefault     bool   `json:"is_default"`
}

type OrderItem struct {
	ID             string
	OrderID        string
	ListingID      string
	VariantID      string
	Title          string
	VariantName    string
	Quantity       int32
	UnitPrice      int64
	ImageURL       string
	BundleID       string
	BundleDiscount int64
}

type Order struct {
	ID              string
	BuyerID         string
	SellerID        string
	Status          OrderStatus
	TotalAmount     int64
	Currency        string
	ShippingAddress Address
	Items           []OrderItem
	TrackingNumber  string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ShippingFee     int64
	PaymentMethod   int32
	ItemsSubtotal   int64
	VoucherCode     string
	DiscountAmount  int64
	// PaidAt is when the Pending -> Paid compare-and-set succeeded; nil when the
	// order was never paid or was paid before migration 0007.
	PaidAt *time.Time
	// PaymentDueAt is the deadline of an unpaid online-pay order, snapshotted at
	// placement; nil for COD and for orders placed before migration 0008.
	PaymentDueAt *time.Time
	// CancelReason is the closed orderv1.CancelReason code stored by the claim that
	// won the move to Cancelled; 0 = unspecified.
	CancelReason int32
	// PaymentReminderSentAt is stamped once by MarkReminderSent when the payment
	// reminder is emitted; nil until then.
	PaymentReminderSentAt *time.Time
	// ShippedAt is stamped by the move to Shipped; AutoCompleteAt is ShippedAt plus
	// the auto-complete duration and is cleared by the move to Completed.
	ShippedAt      *time.Time
	AutoCompleteAt *time.Time
	// CompletedAt and ReturnWindowEndsAt are stamped by the move to Completed.
	CompletedAt        *time.Time
	ReturnWindowEndsAt *time.Time
	// ShipBy is the seller's ship-by deadline: stamped at payment (online) or at
	// placement (COD) and never moved afterwards.
	ShipBy                 *time.Time
	CheckoutID             string
	PlatformVoucherCode    string
	PlatformDiscountAmount int64
	VoucherSettleState     int32
	// CompletedBy is the orderv1.CompletedBy of the write that won the move to
	// Completed; it is set on the row that write returns and is not persisted.
	CompletedBy int32
}

type OrderRepository interface {
	CreateOrder(ctx context.Context, order Order) (Order, error)
	GetOrder(ctx context.Context, id string) (Order, error)
	ListBuyerOrders(ctx context.Context, buyerID string, statusFilter int32) ([]Order, error)
	ListSellerOrders(ctx context.Context, sellerID string, f SellerOrdersFilter) (SellerOrdersResult, error)
	HasCompletedOrder(ctx context.Context, buyerID string) (bool, error)
	// UpdateOrderStatusFrom is the only status write: a compare-and-set that moves
	// the order to `to` only if its status at the moment of the write is one of
	// allowedFrom. It returns ErrOrderNotFound or ErrStatusConflict otherwise. A move
	// to Paid records paid_at and writes the OrderPaid outbox row in the same
	// transaction; a won move to Cancelled writes the OrderCancelled outbox row in
	// the same transaction. trackingNumber, when non-empty, is stored with the change.
	UpdateOrderStatusFrom(ctx context.Context, id string, to OrderStatus, allowedFrom []OrderStatus, trackingNumber string, opts ...StatusOption) (Order, error)
	// FindReminderDue returns up to limit Pending online-pay orders with a deadline,
	// not yet reminded, whose reminder window is open: deadline-before <= now <
	// deadline (inclusive start, exclusive deadline), earliest deadline first.
	FindReminderDue(ctx context.Context, now time.Time, before time.Duration, limit int) ([]Order, error)
	// MarkReminderSent is the once-only compare-and-set: it stamps
	// payment_reminder_sent_at = now and writes the OrderPaymentReminder outbox row
	// in the same transaction, only if the order is still Pending and unstamped.
	// Otherwise it returns ErrOrderNotFound or ErrStatusConflict and writes nothing.
	MarkReminderSent(ctx context.Context, id string, now time.Time) (Order, error)
}

// ReminderOutboxBuilder turns an order that has just been stamped as reminded
// into the OrderPaymentReminder outbox row written in the same transaction.
type ReminderOutboxBuilder func(order Order) (outbox.Row, error)

// WithReminderOutbox makes every won MarkReminderSent write the reminder outbox
// row built by b in the SAME transaction as the stamp.
func WithReminderOutbox(b ReminderOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.reminderOutbox = b }
}

// StatusOption tunes one UpdateOrderStatusFrom write.
type StatusOption func(*statusConfig)

type statusConfig struct{ cancelReason, completedBy int32 }

// WithCompletedBy records who completed the order (an orderv1.CompletedBy) when the
// write wins a move to Completed; it is ignored for every other move.
func WithCompletedBy(by int32) StatusOption {
	return func(c *statusConfig) { c.completedBy = by }
}

// WithCancelReason stores reason on the order when the write wins a move to
// Cancelled; it is ignored for every other move.
func WithCancelReason(reason int32) StatusOption {
	return func(c *statusConfig) { c.cancelReason = reason }
}

func newStatusConfig(opts []StatusOption) statusConfig {
	var c statusConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

// PaidOutboxBuilder turns an order that has just transitioned to PAID into the
// outbox row to persist alongside that transition (ADR-0013). order.UpdatedAt is
// the transition timestamp. The builder is injected (internal/events owns the
// envelope/contract) so the repository stays free of an events dependency.
type PaidOutboxBuilder func(order Order) (outbox.Row, error)

// CancelledOutboxBuilder turns an order that has just won the claim to CANCELLED
// into the outbox row to persist alongside that claim. order is the row the
// compare-and-set returned: PaidAt is set iff the order was cancelled from Paid
// (paid_at is written only by the move to Paid, and only Pending/Paid cancel).
type CancelledOutboxBuilder func(order Order) (outbox.Row, error)

// OrderRepoOption customizes an order repository.
// PlacedOutboxBuilder turns an order that has just been placed into the OrderPlaced
// outbox row written in the placement transaction.
type PlacedOutboxBuilder func(order Order) (outbox.Row, error)

// WithPlacedOutbox makes PlaceOrders write one OrderPlaced outbox row per order in
// the same transaction as the placement.
func WithPlacedOutbox(b PlacedOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.placedOutbox = b }
}

type OrderRepoOption func(*orderRepoConfig)

// CompletedOutboxBuilder turns an order that has just won the move to Completed
// into the OrderCompleted outbox row written in the same transaction.
type CompletedOutboxBuilder func(order Order) (outbox.Row, error)

// WithCompletedOutbox makes every won move to Completed write the row built by b in
// the SAME transaction as the status change.
func WithCompletedOutbox(b CompletedOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.completedOutbox = b }
}

// WithAutoCompleteAfter sets how long after shipping auto_complete_at is stamped.
func WithAutoCompleteAfter(d time.Duration) OrderRepoOption {
	return func(c *orderRepoConfig) { c.autoCompleteAfter = d }
}

// WithReturnWindow sets how long after completion the return window stays open.
func WithReturnWindow(d time.Duration) OrderRepoOption {
	return func(c *orderRepoConfig) { c.returnWindow = d }
}

// WithShipByAfter sets how long after payment (or COD placement) ship_by is stamped.
func WithShipByAfter(d time.Duration) OrderRepoOption {
	return func(c *orderRepoConfig) { c.shipByAfter = d }
}

// durSecs returns d in seconds, or nil (SQL NULL) when d is not configured.
func durSecs(d time.Duration) *float64 {
	if d <= 0 {
		return nil
	}
	s := d.Seconds()
	return &s
}

func stampAfter(t time.Time, d time.Duration) *time.Time {
	if d <= 0 {
		return nil
	}
	v := t.Add(d)
	return &v
}

type orderRepoConfig struct {
	paidOutbox         PaidOutboxBuilder
	cancelledOutbox    CancelledOutboxBuilder
	placedOutbox       PlacedOutboxBuilder
	reminderOutbox     ReminderOutboxBuilder
	completedOutbox    CompletedOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	shippedOutbox      ShipmentOutboxBuilder

	autoCompleteAfter, returnWindow, shipByAfter time.Duration
}

// WithShippedOutbox makes every won move to SHIPPED write an OrderShipped outbox
// row built by b in the SAME transaction as the status update.
func WithShippedOutbox(b ShipmentOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.shippedOutbox = b }
}

// WithPaidOutbox makes every first transition to PAID write an outbox row built
// by b in the SAME transaction as the status update. If building or enqueueing
// the row fails, the status change is rolled back too.
func WithPaidOutbox(b PaidOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.paidOutbox = b }
}

// WithCancelledOutbox makes every won claim to CANCELLED write an outbox row
// built by b in the SAME transaction as the status update. A lost claim writes
// nothing; if building or enqueueing the row fails, the cancel is rolled back too.
func WithCancelledOutbox(b CancelledOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.cancelledOutbox = b }
}

func newOrderRepoConfig(opts []OrderRepoOption) orderRepoConfig {
	var c orderRepoConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

type PostgresOrderRepository struct {
	pool               *pgxpool.Pool
	outbox             *outbox.Store
	paidOutbox         PaidOutboxBuilder
	cancelledOutbox    CancelledOutboxBuilder
	placedOutbox       PlacedOutboxBuilder
	reminderOutbox     ReminderOutboxBuilder
	completedOutbox    CompletedOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	shippedOutbox      ShipmentOutboxBuilder

	autoCompleteAfter, returnWindow, shipByAfter time.Duration
}

func NewPostgresOrderRepository(pool *pgxpool.Pool, ob *outbox.Store, opts ...OrderRepoOption) *PostgresOrderRepository {
	cfg := newOrderRepoConfig(opts)
	return &PostgresOrderRepository{
		pool: pool, outbox: ob, paidOutbox: cfg.paidOutbox, cancelledOutbox: cfg.cancelledOutbox, placedOutbox: cfg.placedOutbox, reminderOutbox: cfg.reminderOutbox,
		completedOutbox: cfg.completedOutbox, listingSalesOutbox: cfg.listingSalesOutbox, shippedOutbox: cfg.shippedOutbox, autoCompleteAfter: cfg.autoCompleteAfter, returnWindow: cfg.returnWindow, shipByAfter: cfg.shipByAfter,
	}
}

const (
	orderColumns     = `id, buyer_id, seller_id, status, total_amount, currency, shipping_address, tracking_number, created_at, updated_at, shipping_fee, items_subtotal, payment_method, voucher_code, discount_amount, paid_at, payment_due_at, cancel_reason, payment_reminder_sent_at, shipped_at, auto_complete_at, completed_at, return_window_ends_at, ship_by, checkout_id, platform_voucher_code, platform_discount_amount, voucher_settle_state`
	orderItemColumns = `id, order_id, listing_id, variant_id, title, variant_name, quantity, unit_price, image_url, bundle_id, bundle_discount`
)

func scanOrder(row pgx.Row, o *Order) error {
	var addrRaw []byte
	var statusInt int32
	var paidAt, dueAt, remindedAt *time.Time
	if err := row.Scan(&o.ID, &o.BuyerID, &o.SellerID, &statusInt, &o.TotalAmount, &o.Currency, &addrRaw, &o.TrackingNumber, &o.CreatedAt, &o.UpdatedAt, &o.ShippingFee, &o.ItemsSubtotal, &o.PaymentMethod, &o.VoucherCode, &o.DiscountAmount, &paidAt, &dueAt, &o.CancelReason, &remindedAt, &o.ShippedAt, &o.AutoCompleteAt, &o.CompletedAt, &o.ReturnWindowEndsAt, &o.ShipBy, &o.CheckoutID, &o.PlatformVoucherCode, &o.PlatformDiscountAmount, &o.VoucherSettleState); err != nil {
		return err
	}
	o.PaidAt = paidAt
	o.PaymentDueAt = dueAt
	o.PaymentReminderSentAt = remindedAt
	o.Status = OrderStatus(statusInt)
	if len(addrRaw) > 0 {
		_ = json.Unmarshal(addrRaw, &o.ShippingAddress)
	}
	return nil
}

func (r *PostgresOrderRepository) CreateOrder(ctx context.Context, order Order) (Order, error) {
	if order.ID == "" {
		order.ID = uuid.NewString()
	}
	if order.Currency == "" {
		order.Currency = "VND"
	}
	if order.Status == 0 {
		order.Status = OrderStatusPending
	}
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := insertOrderTx(ctx, tx, &order); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return order, nil
}

// insertOrderTx inserts an order (ID, Currency, Status and timestamps already set)
// and its items inside tx, filling the item ids.
func insertOrderTx(ctx context.Context, tx pgx.Tx, order *Order) error {
	addrBytes, err := json.Marshal(order.ShippingAddress)
	if err != nil {
		return fmt.Errorf("marshal address: %w", err)
	}
	const qOrder = `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, currency, shipping_address, tracking_number, created_at, updated_at, shipping_fee, items_subtotal, payment_method, voucher_code, discount_amount, payment_due_at, ship_by, checkout_id, platform_voucher_code, platform_discount_amount)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`
	if _, err := tx.Exec(ctx, qOrder, order.ID, order.BuyerID, order.SellerID, int32(order.Status), order.TotalAmount, order.Currency, addrBytes, order.TrackingNumber, order.CreatedAt, order.UpdatedAt, order.ShippingFee, order.ItemsSubtotal, order.PaymentMethod, order.VoucherCode, order.DiscountAmount, order.PaymentDueAt, order.ShipBy, order.CheckoutID, order.PlatformVoucherCode, order.PlatformDiscountAmount); err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	for i := range order.Items {
		item := &order.Items[i]
		if item.ID == "" {
			item.ID = uuid.NewString()
		}
		item.OrderID = order.ID
		const qItem = `INSERT INTO order_items (id, order_id, listing_id, variant_id, title, variant_name, quantity, unit_price, image_url, bundle_id, bundle_discount)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
		if _, err := tx.Exec(ctx, qItem, item.ID, item.OrderID, item.ListingID, item.VariantID, item.Title, item.VariantName, item.Quantity, item.UnitPrice, item.ImageURL, item.BundleID, item.BundleDiscount); err != nil {
			return fmt.Errorf("insert order item: %w", err)
		}
	}
	return nil
}

// rowQuerier is satisfied by both *pgxpool.Pool and pgx.Tx.
type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *PostgresOrderRepository) loadItems(ctx context.Context, orderID string) ([]OrderItem, error) {
	return loadOrderItems(ctx, r.pool, orderID)
}

func loadOrderItems(ctx context.Context, q rowQuerier, orderID string) ([]OrderItem, error) {
	const sqlQ = `SELECT ` + orderItemColumns + ` FROM order_items WHERE order_id = $1`
	rows, err := q.Query(ctx, sqlQ, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []OrderItem
	for rows.Next() {
		var item OrderItem
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ListingID, &item.VariantID, &item.Title, &item.VariantName, &item.Quantity, &item.UnitPrice, &item.ImageURL, &item.BundleID, &item.BundleDiscount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresOrderRepository) GetOrder(ctx context.Context, id string) (Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders WHERE id = $1`
	var o Order
	if err := scanOrder(r.pool.QueryRow(ctx, q, id), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return Order{}, ErrOrderNotFound
		}
		return Order{}, fmt.Errorf("get order %q: %w", id, err)
	}
	items, err := r.loadItems(ctx, o.ID)
	if err != nil {
		return Order{}, fmt.Errorf("load items for order %q: %w", id, err)
	}
	o.Items = items
	return o, nil
}

func (r *PostgresOrderRepository) ListBuyerOrders(ctx context.Context, buyerID string, statusFilter int32) ([]Order, error) {
	var q string
	var args []any
	if statusFilter > 0 {
		q = `SELECT ` + orderColumns + ` FROM orders WHERE buyer_id = $1 AND status = $2 ORDER BY created_at DESC`
		args = []any{buyerID, statusFilter}
	} else {
		q = `SELECT ` + orderColumns + ` FROM orders WHERE buyer_id = $1 ORDER BY created_at DESC`
		args = []any{buyerID}
	}

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list buyer orders: %w", err)
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range orders {
		items, err := r.loadItems(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		orders[i].Items = items
	}
	return orders, nil
}

func (r *PostgresOrderRepository) ListOrdersByCheckout(ctx context.Context, checkoutID string) ([]Order, error) {
	if checkoutID == "" {
		return nil, nil
	}
	const q = `SELECT ` + orderColumns + ` FROM orders WHERE checkout_id = $1 ORDER BY created_at, id`
	rows, err := r.pool.Query(ctx, q, checkoutID)
	if err != nil {
		return nil, fmt.Errorf("list orders by checkout: %w", err)
	}
	defer rows.Close()
	var orders []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range orders {
		items, err := r.loadItems(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		orders[i].Items = items
	}
	return orders, nil
}

func (r *PostgresOrderRepository) HasCompletedOrder(ctx context.Context, buyerID string) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM orders WHERE buyer_id = $1 AND status = $2)`
	var has bool
	if err := r.pool.QueryRow(ctx, q, buyerID, int32(OrderStatusCompleted)).Scan(&has); err != nil {
		return false, fmt.Errorf("has completed order: %w", err)
	}
	return has, nil
}

type SellerOrdersCursor struct {
	CreatedAt time.Time
	ID        string
}

type SellerOrdersFilter struct {
	Statuses []OrderStatus
	Query    string
	Paged    bool
	PageSize int32
	Cursor   *SellerOrdersCursor
}

type StatusCount struct {
	Status OrderStatus
	Count  int64
}

type SellerOrdersResult struct {
	Orders []Order
	Next   *SellerOrdersCursor
	Total  int64
	Counts []StatusCount
}

const (
	DefaultSellerPageSize = 20
	MaxSellerPageSize     = 100
)

func SellerPageSize(n int32) int {
	switch {
	case n <= 0:
		return DefaultSellerPageSize
	case n > MaxSellerPageSize:
		return MaxSellerPageSize
	}
	return int(n)
}

var sellerStatusOrder = []OrderStatus{OrderStatusPending, OrderStatusPaid, OrderStatusShipped, OrderStatusCompleted, OrderStatusCancelled}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *PostgresOrderRepository) ListSellerOrders(ctx context.Context, sellerID string, f SellerOrdersFilter) (SellerOrdersResult, error) {
	var res SellerOrdersResult
	base := `seller_id = $1`
	args := []any{sellerID}
	if f.Query != "" {
		args = append(args, "%"+escapeLike(f.Query)+"%")
		p := len(args)
		args = append(args, escapeLike(f.Query)+"%")
		base += fmt.Sprintf(` AND (id ILIKE $%d ESCAPE '\' OR EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = orders.id AND i.title ILIKE $%d ESCAPE '\'))`, p+1, p)
	}

	countRows, err := r.pool.Query(ctx, `SELECT status, count(*) FROM orders WHERE `+base+` GROUP BY status`, args...)
	if err != nil {
		return res, fmt.Errorf("count seller orders: %w", err)
	}
	byStatus := map[OrderStatus]int64{}
	for countRows.Next() {
		var st int32
		var n int64
		if err := countRows.Scan(&st, &n); err != nil {
			countRows.Close()
			return res, err
		}
		byStatus[OrderStatus(st)] = n
	}
	countRows.Close()
	if err := countRows.Err(); err != nil {
		return res, err
	}
	for _, st := range sellerStatusOrder {
		res.Counts = append(res.Counts, StatusCount{Status: st, Count: byStatus[st]})
	}

	where := base
	if len(f.Statuses) > 0 {
		args = append(args, statusInts(f.Statuses))
		where += fmt.Sprintf(` AND status = ANY($%d)`, len(args))
		for _, st := range f.Statuses {
			res.Total += byStatus[st]
		}
	} else {
		for _, n := range byStatus {
			res.Total += n
		}
	}

	q := `SELECT ` + orderColumns + ` FROM orders WHERE ` + where
	size := 0
	if f.Paged {
		size = SellerPageSize(f.PageSize)
		if f.Cursor != nil {
			args = append(args, f.Cursor.CreatedAt, f.Cursor.ID)
			q += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d)`, len(args)-1, len(args))
		}
	}
	q += ` ORDER BY created_at DESC, id DESC`
	if f.Paged {
		args = append(args, size+1)
		q += fmt.Sprintf(` LIMIT $%d`, len(args))
	}
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return res, fmt.Errorf("list seller orders: %w", err)
	}
	defer rows.Close()
	var orders []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return res, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	if f.Paged && len(orders) > size {
		orders = orders[:size]
		last := orders[size-1]
		res.Next = &SellerOrdersCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	if len(orders) > 0 {
		ids := make([]string, len(orders))
		idx := make(map[string]int, len(orders))
		for i, o := range orders {
			ids[i] = o.ID
			idx[o.ID] = i
		}
		itemRows, err := r.pool.Query(ctx, `SELECT `+orderItemColumns+` FROM order_items WHERE order_id = ANY($1)`, ids)
		if err != nil {
			return res, fmt.Errorf("load seller order items: %w", err)
		}
		defer itemRows.Close()
		for itemRows.Next() {
			var item OrderItem
			if err := itemRows.Scan(&item.ID, &item.OrderID, &item.ListingID, &item.VariantID, &item.Title, &item.VariantName, &item.Quantity, &item.UnitPrice, &item.ImageURL, &item.BundleID, &item.BundleDiscount); err != nil {
				return res, err
			}
			i := idx[item.OrderID]
			orders[i].Items = append(orders[i].Items, item)
		}
		if err := itemRows.Err(); err != nil {
			return res, err
		}
	}
	res.Orders = orders
	return res, nil
}

func statusInts(st []OrderStatus) []int32 {
	out := make([]int32, len(st))
	for i, x := range st {
		out[i] = int32(x)
	}
	return out
}

func (r *PostgresOrderRepository) UpdateOrderStatusFrom(ctx context.Context, id string, to OrderStatus, allowedFrom []OrderStatus, trackingNumber string, opts ...StatusOption) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := r.updateStatusTx(ctx, tx, id, to, allowedFrom, trackingNumber, newStatusConfig(opts), nil)
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, nil
}

func (r *PostgresOrderRepository) ShipOrder(ctx context.Context, id string, allowedFrom []OrderStatus, s Shipment) (Order, Shipment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, Shipment{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := r.updateStatusTx(ctx, tx, id, OrderStatusShipped, allowedFrom, s.TrackingCode, newStatusConfig(nil), &s)
	if err != nil {
		return Order{}, Shipment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, Shipment{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, s, nil
}

func (r *PostgresOrderRepository) updateStatusTx(ctx context.Context, tx pgx.Tx, id string, to OrderStatus, allowedFrom []OrderStatus, trackingNumber string, cfg statusConfig, ship *Shipment) (Order, error) {
	// The status condition is decided by this UPDATE itself (row lock), never by
	// an earlier read. paid_at is recorded by the move to Paid and nothing else.
	const q = `UPDATE orders SET status = $2, updated_at = now(),
			tracking_number = CASE WHEN $4 <> '' THEN $4 ELSE tracking_number END,
			paid_at = CASE WHEN $2 = 2 THEN now() ELSE paid_at END,
			cancel_reason = CASE WHEN $2 = 5 THEN $5::int ELSE cancel_reason END,
			ship_by = CASE WHEN $2 = 2 THEN now() + make_interval(secs => $6::float8) ELSE ship_by END,
			shipped_at = CASE WHEN $2 = 3 THEN now() ELSE shipped_at END,
			auto_complete_at = CASE WHEN $2 = 3 THEN now() + make_interval(secs => $7::float8)
			                        WHEN $2 = 4 THEN NULL ELSE auto_complete_at END,
			completed_at = CASE WHEN $2 = 4 THEN now() ELSE completed_at END,
			return_window_ends_at = CASE WHEN $2 = 4 THEN now() + make_interval(secs => $8::float8) ELSE return_window_ends_at END,
			voucher_settle_state = CASE
				WHEN COALESCE(voucher_code, '') = '' AND COALESCE(platform_voucher_code, '') = '' THEN voucher_settle_state
				WHEN $2 = 2 THEN 1
				WHEN $2 = 4 AND payment_method IN ($9::int, 0) THEN 1
				WHEN $2 = 5 AND paid_at IS NULL THEN 2
				ELSE voucher_settle_state END
		WHERE id = $1 AND status = ANY($3)
		  AND NOT ($2 = 3 AND status = 1 AND payment_method NOT IN ($9::int, 0))
		RETURNING ` + orderColumns
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, q, id, int32(to), statusInts(allowedFrom), trackingNumber, cfg.cancelReason, durSecs(r.shipByAfter), durSecs(r.autoCompleteAfter), durSecs(r.returnWindow), CodPaymentMethod), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if qerr := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return Order{}, fmt.Errorf("check order %q: %w", id, qerr)
			}
			if !exists {
				return Order{}, ErrOrderNotFound
			}
			return Order{}, ErrStatusConflict
		}
		return Order{}, fmt.Errorf("update order status: %w", err)
	}
	items, err := loadOrderItems(ctx, tx, o.ID)
	if err != nil {
		return Order{}, err
	}
	o.Items = items

	// Domain-fact event (ADR-0013): the order.events row commits or rolls back with
	// the status change. Only Pending -> Paid reaches here with to == Paid, so it is
	// written once per order.
	if to == OrderStatusPaid && r.paidOutbox != nil {
		row, err := r.paidOutbox(o)
		if err != nil {
			return Order{}, fmt.Errorf("build order paid outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return Order{}, err
		}
	}
	// Only the caller that won the claim reaches here, so an order is cancelled
	// (and its OrderCancelled fact written) at most once.
	if to == OrderStatusCancelled && r.cancelledOutbox != nil {
		row, err := r.cancelledOutbox(o)
		if err != nil {
			return Order{}, fmt.Errorf("build order cancelled outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return Order{}, err
		}
	}
	if r.listingSalesOutbox != nil {
		switch to {
		case OrderStatusPaid:
			if err := countOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID); err != nil {
				return Order{}, err
			}
		case OrderStatusCancelled:
			if err := reverseOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID); err != nil {
				return Order{}, err
			}
		}
	}
	if to == OrderStatusCompleted && r.listingSalesOutbox != nil && o.PaymentMethod == CodPaymentMethod {
		if err := countOrderSalesAs(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID, "completed"); err != nil {
			return Order{}, err
		}
	}
	if to == OrderStatusCompleted {
		o.CompletedBy = cfg.completedBy
		if r.completedOutbox != nil {
			row, err := r.completedOutbox(o)
			if err != nil {
				return Order{}, fmt.Errorf("build order completed outbox row: %w", err)
			}
			if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
				return Order{}, err
			}
		}
	}
	if to == OrderStatusShipped {
		if err := r.writeShipped(ctx, tx, o, ship); err != nil {
			return Order{}, err
		}
	}
	return o, nil
}

func (r *PostgresOrderRepository) writeShipped(ctx context.Context, tx pgx.Tx, o Order, ship *Shipment) error {
	s := Shipment{ID: o.ID, Status: ShipmentStatusPending, CreatedAt: time.Now(), TrackingCode: o.TrackingNumber}
	if o.ShippedAt != nil {
		s.CreatedAt = *o.ShippedAt
	}
	if ship != nil {
		if err := insertShipmentTx(ctx, tx, ship); err != nil {
			return err
		}
		ship.BuyerID, ship.SellerID = o.BuyerID, o.SellerID
		s = *ship
	}
	s.OrderID, s.BuyerID, s.SellerID = o.ID, o.BuyerID, o.SellerID
	if r.shippedOutbox == nil {
		return nil
	}
	row, err := r.shippedOutbox(s)
	if err != nil {
		return fmt.Errorf("build order shipped outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}

const (
	VoucherSettleNone    int32 = 0
	VoucherSettleCommit  int32 = 1
	VoucherSettleRelease int32 = 2
)

type VoucherSettleStore interface {
	ListVoucherUnsettled(ctx context.Context, limit int) ([]Order, error)
	ClearVoucherSettleState(ctx context.Context, id string, expected int32) (bool, error)
}

func (r *PostgresOrderRepository) ListVoucherUnsettled(ctx context.Context, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE voucher_settle_state <> 0
		ORDER BY updated_at, id LIMIT $1`
	rows, err := r.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("list orders owing a voucher call: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) ClearVoucherSettleState(ctx context.Context, id string, expected int32) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE orders SET voucher_settle_state = 0 WHERE id = $1 AND voucher_settle_state = $2`, id, expected)
	if err != nil {
		return false, fmt.Errorf("clear voucher settle state: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ExpiryFinder is implemented by order stores that can list unpaid orders past
// their payment deadline. FindExpired returns up to limit Pending online-pay
// orders whose deadline is strictly before now, earliest deadline first.
type ExpiryFinder interface {
	FindExpired(ctx context.Context, now time.Time, limit int) ([]Order, error)
}

// AutoCompleteFinder is implemented by order stores that can list SHIPPED orders
// whose auto_complete_at has passed and that no return blocks (a PENDING return,
// or an APPROVED one on an online-paid order), oldest deadline first.
type AutoCompleteFinder interface {
	ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]Order, error)
}

func (r *PostgresOrderRepository) ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders o
		WHERE o.status = $1 AND o.auto_complete_at IS NOT NULL AND o.auto_complete_at <= $2
		  AND NOT EXISTS (SELECT 1 FROM order_returns r WHERE r.order_id = o.id
		                  AND (r.status = $3 OR (r.status = $4 AND o.paid_at IS NOT NULL)))
		ORDER BY o.auto_complete_at, o.id LIMIT $5`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusShipped), now, int32(ReturnStatusPending), int32(ReturnStatusApproved), limit)
	if err != nil {
		return nil, fmt.Errorf("list auto-completable orders: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

// CodPaymentMethod is paymentv1.PaymentMethod_PAYMENT_METHOD_COD; COD orders have
// no payment deadline and are never reminded.
const CodPaymentMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)

func (r *PostgresOrderRepository) FindReminderDue(ctx context.Context, now time.Time, before time.Duration, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE status = $1 AND payment_method <> $2 AND payment_due_at IS NOT NULL
		  AND payment_reminder_sent_at IS NULL
		  AND payment_due_at - make_interval(secs => $3) <= $4 AND payment_due_at > $4
		ORDER BY payment_due_at, id LIMIT $5`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusPending), CodPaymentMethod, before.Seconds(), now, limit)
	if err != nil {
		return nil, fmt.Errorf("find reminder due: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) FindExpired(ctx context.Context, now time.Time, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE status = $1 AND payment_method <> $2 AND payment_due_at IS NOT NULL AND payment_due_at < $3
		ORDER BY payment_due_at, id LIMIT $4`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusPending), CodPaymentMethod, now, limit)
	if err != nil {
		return nil, fmt.Errorf("find expired: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) MarkReminderSent(ctx context.Context, id string, now time.Time) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const q = `UPDATE orders SET payment_reminder_sent_at = $2
		WHERE id = $1 AND status = $3 AND payment_reminder_sent_at IS NULL
		RETURNING ` + orderColumns
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, q, id, now, int32(OrderStatusPending)), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if qerr := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return Order{}, fmt.Errorf("check order %q: %w", id, qerr)
			}
			if !exists {
				return Order{}, ErrOrderNotFound
			}
			return Order{}, ErrStatusConflict
		}
		return Order{}, fmt.Errorf("mark reminder sent: %w", err)
	}
	items, err := loadOrderItems(ctx, tx, o.ID)
	if err != nil {
		return Order{}, err
	}
	o.Items = items
	if r.reminderOutbox != nil {
		row, err := r.reminderOutbox(o)
		if err != nil {
			return Order{}, fmt.Errorf("build payment reminder outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, nil
}

type UserObligations struct {
	OpenBuyerOrders  int32
	OpenSellerOrders int32
	OpenReturns      int32
}

func (r *PostgresOrderRepository) UserObligations(ctx context.Context, userID string) (UserObligations, error) {
	const q = `SELECT
		(SELECT count(*) FROM orders WHERE buyer_id = $1 AND status = ANY($2)),
		(SELECT count(*) FROM orders WHERE seller_id = $1 AND status = ANY($2)),
		(SELECT count(*) FROM order_returns WHERE (buyer_id = $1 OR seller_id = $1) AND status = ANY($3))`
	openOrders := []int32{int32(OrderStatusPending), int32(OrderStatusPaid), int32(OrderStatusShipped)}
	openReturns := []int32{int32(ReturnStatusPending), int32(ReturnStatusApproved)}
	var out UserObligations
	if err := r.pool.QueryRow(ctx, q, userID, openOrders, openReturns).Scan(&out.OpenBuyerOrders, &out.OpenSellerOrders, &out.OpenReturns); err != nil {
		return UserObligations{}, fmt.Errorf("user obligations: %w", err)
	}
	return out, nil
}

const erasedMask = "Đã xóa"

func (r *PostgresOrderRepository) EraseUser(ctx context.Context, userID string) (err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erase user: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const maskAddress = `UPDATE orders SET shipping_address = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
		shipping_address,
		'{recipient_name}', to_jsonb($2::text), false),
		'{phone}', to_jsonb($2::text), false),
		'{street}', to_jsonb($2::text), false),
		'{ward}', to_jsonb($2::text), false),
		'{district}', to_jsonb($2::text), false),
		'{city}', to_jsonb($2::text), false)
		WHERE buyer_id = $1`
	if _, err := tx.Exec(ctx, maskAddress, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask addresses: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE order_returns SET reason = $2 WHERE buyer_id = $1`, userID, erasedMask); err != nil {
		return fmt.Errorf("erase user: mask return reasons: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("erase user: delete cart: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erase user: commit: %w", err)
	}
	return nil
}
