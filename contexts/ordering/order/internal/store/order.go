package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

var ErrOrderNotFound = errors.New("order not found")

// ErrStatusConflict is returned by UpdateOrderStatusFrom when the order exists but
// is no longer in one of the allowed source statuses at the moment of the write.
var ErrStatusConflict = errors.New("order status changed concurrently")

var ErrOrderNotDelivered = errors.New("the order is not delivered yet")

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
	Province      int32  `json:"province_code"`
	ProvinceName  string `json:"province_name"`
	WardCode      string `json:"ward_code"`
	WardName      string `json:"ward_name"`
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
	GoodsValue     int64
	ReservationID  string
}

type Order struct {
	ID              string
	BuyerID         string
	SellerID        string
	ShopID          string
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
	// order was never paid.
	PaidAt *time.Time
	// PaymentDueAt is the deadline of an unpaid online-pay order, snapshotted at
	// placement; nil for COD.
	PaymentDueAt *time.Time
	// CancelReason is the closed orderv1.CancelReason code stored by the claim that
	// won the move to Cancelled; 0 = unspecified.
	CancelReason int32
	// PaymentReminderSentAt is stamped once by MarkReminderSent when the payment
	// reminder is emitted; nil until then.
	PaymentReminderSentAt *time.Time
	ShipReminderSentAt    *time.Time
	// ShippedAt is stamped by the move to Shipped; AutoCompleteAt is ShippedAt plus
	// the auto-complete duration and is cleared by the move to Completed.
	ShippedAt      *time.Time
	DeliveredAt    *time.Time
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
	FlashReleaseOwed       bool
	XuAmount               int64
	CancelUndo             *Undo
	// DirectRefundedAmount is the sum of the goodwill refunds of the order, for display only.
	DirectRefundedAmount int64
	GoodsPaid            int64
	ShippingPaid         int64
	UndoneGoods          int64
	UndoneShipping       int64
	ReturnsClosedAt      *time.Time
	BuyerErased          bool
	SellerErased         bool
	ShipFromProvince     int32
	EstimatedDeliveryAt  *time.Time
	// CompletedBy is the orderv1.CompletedBy of the write that won the move to
	// Completed; it is set on the row that write returns and is not persisted.
	CompletedBy int32
	// GoodsClosed tells that an earlier undo closed the goods; the completion of an order that was not paid online
	// sets it on the row it hands to its outbox builder and it is not persisted.
	GoodsClosed bool
}

type OrderRepository interface {
	CreateOrder(ctx context.Context, order Order) (Order, error)
	GetOrder(ctx context.Context, id string) (Order, error)
	ListBuyerOrders(ctx context.Context, buyerID string, statusFilter int32) ([]Order, error)
	ListSellerOrders(ctx context.Context, sellerID string, f SellerOrdersFilter) (SellerOrdersResult, error)
	HasCompletedOrder(ctx context.Context, buyerID string) (bool, error)
	HasMoneyPurchase(ctx context.Context, buyerID string) (bool, error)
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
	FindLateShipments(ctx context.Context, now time.Time, limit int) ([]Order, error)
	MarkShipReminderSent(ctx context.Context, id string, now time.Time) (Order, error)
	FindExpired(ctx context.Context, now time.Time, limit int) ([]Order, error)
	ListCancellableOfBannedSellers(ctx context.Context, limit int) ([]Order, error)
	ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]Order, error)
	ListOrdersByCheckout(ctx context.Context, checkoutID string) ([]Order, error)
	ListVoucherUnsettled(ctx context.Context, after VoucherSettleCursor, limit int) ([]Order, error)
	ClearVoucherSettleState(ctx context.Context, id string, expected int32) (bool, error)
	ListFlashReleaseOwed(ctx context.Context, cancelledBefore time.Time, after OwedReleaseCursor, limit int) ([]Order, error)
	ClearFlashReleaseOwed(ctx context.Context, id string) error
	ApplyUndoAnswer(ctx context.Context, a UndoAnswer, now time.Time) (bool, error)
	AskUndosAgain(ctx context.Context, now time.Time, limit int) (int, error)
	GetUndoState(ctx context.Context, undoID string) (UndoState, error)
	RetryUndo(ctx context.Context, undoID string, by By, now time.Time) (paymentv1.UndoBookingState, error)
}

func (o Order) GoodsAmount() int64 { return goodsAmount(o.Value(), o.ShippingFee) }

func (o Order) Value() int64 { return o.TotalAmount + o.XuAmount }

func goodsAmount(value, shipping int64) int64 {
	if value > shipping {
		return value - shipping
	}
	return value
}

// ReminderOutboxBuilder turns an order that has just been stamped as reminded
// into the OrderPaymentReminder outbox row written in the same transaction.
type ReminderOutboxBuilder func(order Order) (outbox.Row, error)

// WithReminderOutbox makes every won MarkReminderSent write the reminder outbox
// row built by b in the SAME transaction as the stamp.
func WithReminderOutbox(b ReminderOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.reminderOutbox = b }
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
	undoOutbox         UndoOutboxBuilder
	undoRepeatOutbox   UndoRepeatOutboxBuilder
	placedOutbox       PlacedOutboxBuilder
	reminderOutbox     ReminderOutboxBuilder
	shipReminderOutbox ShipReminderOutboxBuilder
	completedOutbox    CompletedOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	shippedOutbox      ShipmentOutboxBuilder
	closedClaimOutbox  ReturnChangedOutboxBuilder
	stageOutbox        StageOutboxBuilder

	autoCompleteAfter, returnWindow, shipByAfter time.Duration
}

func WithShippedOutbox(b ShipmentOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.shippedOutbox = b }
}

func WithStageOutbox(b StageOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.stageOutbox = b }
}

func WithClosedClaimOutbox(b ReturnChangedOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.closedClaimOutbox = b }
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
	undoOutbox         UndoOutboxBuilder
	undoRepeatOutbox   UndoRepeatOutboxBuilder
	placedOutbox       PlacedOutboxBuilder
	reminderOutbox     ReminderOutboxBuilder
	shipReminderOutbox ShipReminderOutboxBuilder
	completedOutbox    CompletedOutboxBuilder
	listingSalesOutbox ListingSalesOutboxBuilder
	shippedOutbox      ShipmentOutboxBuilder
	closedClaimOutbox  ReturnChangedOutboxBuilder
	stageOutbox        StageOutboxBuilder

	autoCompleteAfter, returnWindow, shipByAfter time.Duration
}

func NewPostgresOrderRepository(pool *pgxpool.Pool, ob *outbox.Store, opts ...OrderRepoOption) *PostgresOrderRepository {
	cfg := newOrderRepoConfig(opts)
	return &PostgresOrderRepository{
		pool: pool, outbox: ob, paidOutbox: cfg.paidOutbox, cancelledOutbox: cfg.cancelledOutbox, undoOutbox: cfg.undoOutbox, undoRepeatOutbox: cfg.undoRepeatOutbox, placedOutbox: cfg.placedOutbox, reminderOutbox: cfg.reminderOutbox, shipReminderOutbox: cfg.shipReminderOutbox,
		completedOutbox: cfg.completedOutbox, listingSalesOutbox: cfg.listingSalesOutbox, shippedOutbox: cfg.shippedOutbox, closedClaimOutbox: cfg.closedClaimOutbox, stageOutbox: cfg.stageOutbox, autoCompleteAfter: cfg.autoCompleteAfter, returnWindow: cfg.returnWindow, shipByAfter: cfg.shipByAfter,
	}
}

const orderItemColumns = `id, order_id, listing_id, variant_id, title, variant_name, quantity, unit_price, image_url, bundle_id, bundle_discount, goods_value, reservation_id`

var orderColumns = `id, buyer_id, seller_id, status, total_amount, currency, shipping_address, tracking_number, created_at, updated_at, shipping_fee, items_subtotal, payment_method, voucher_code, discount_amount, paid_at, payment_due_at, cancel_reason, payment_reminder_sent_at, shipped_at, auto_complete_at, completed_at, return_window_ends_at, ship_by, checkout_id, platform_voucher_code, platform_discount_amount, voucher_settle_state, flash_release_owed, ship_reminder_sent_at, xu_amount, (SELECT COALESCE(SUM(u.value), 0)::BIGINT FROM order_undos u WHERE u.order_id = orders.id AND u.kind = '` +
	enumtext.Of(orderv1.UndoKind_UNDO_KIND_GOODWILL) + `'), shop_id, ship_from_province, estimated_delivery_at, goods_paid, shipping_paid, undone_goods, undone_shipping, delivered_at, buyer_erased, seller_erased, returns_closed_at`

func scanOrder(row pgx.Row, o *Order) error {
	var addrRaw []byte
	var statusInt int32
	var paidAt, dueAt, remindedAt *time.Time
	if err := row.Scan(&o.ID, &o.BuyerID, &o.SellerID, &statusInt, &o.TotalAmount, &o.Currency, &addrRaw, &o.TrackingNumber, &o.CreatedAt, &o.UpdatedAt, &o.ShippingFee, &o.ItemsSubtotal, &o.PaymentMethod, &o.VoucherCode, &o.DiscountAmount, &paidAt, &dueAt, &o.CancelReason, &remindedAt, &o.ShippedAt, &o.AutoCompleteAt, &o.CompletedAt, &o.ReturnWindowEndsAt, &o.ShipBy, &o.CheckoutID, &o.PlatformVoucherCode, &o.PlatformDiscountAmount, &o.VoucherSettleState, &o.FlashReleaseOwed, &o.ShipReminderSentAt, &o.XuAmount, &o.DirectRefundedAmount, &o.ShopID, &o.ShipFromProvince, &o.EstimatedDeliveryAt, &o.GoodsPaid, &o.ShippingPaid, &o.UndoneGoods, &o.UndoneShipping, &o.DeliveredAt, &o.BuyerErased, &o.SellerErased, &o.ReturnsClosedAt); err != nil {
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
	order.FillPaid()
	if err := order.SpreadGoods(); err != nil {
		return Order{}, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := insertOrderTx(ctx, tx, &order, nil); err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return order, nil
}

// insertOrderTx inserts an order (ID, Currency, Status and timestamps already set)
// and its items inside tx, filling the item ids.
func insertOrderTx(ctx context.Context, tx pgx.Tx, order *Order, flashHeld *bool) error {
	addrBytes, err := json.Marshal(order.ShippingAddress)
	if err != nil {
		return fmt.Errorf("marshal address: %w", err)
	}
	const qOrder = `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, currency, shipping_address, tracking_number, created_at, updated_at, shipping_fee, items_subtotal, payment_method, voucher_code, discount_amount, payment_due_at, ship_by, checkout_id, platform_voucher_code, platform_discount_amount, flash_held, xu_amount, shop_id, ship_from_province, estimated_delivery_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
		RETURNING goods_paid, shipping_paid`
	if err := tx.QueryRow(ctx, qOrder, order.ID, order.BuyerID, order.SellerID, int32(order.Status), order.TotalAmount, order.Currency, addrBytes, order.TrackingNumber, order.CreatedAt, order.UpdatedAt, order.ShippingFee, order.ItemsSubtotal, order.PaymentMethod, order.VoucherCode, order.DiscountAmount, order.PaymentDueAt, order.ShipBy, order.CheckoutID, order.PlatformVoucherCode, order.PlatformDiscountAmount, flashHeld, order.XuAmount, order.ShopID, order.ShipFromProvince, order.EstimatedDeliveryAt).Scan(&order.GoodsPaid, &order.ShippingPaid); err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	var spread int64
	for _, item := range order.Items {
		spread += item.GoodsValue
	}
	if spread != order.GoodsPaid {
		return fmt.Errorf("insert order %q: its lines are worth %d, %d was paid for goods", order.ID, spread, order.GoodsPaid)
	}
	for i := range order.Items {
		item := &order.Items[i]
		if item.ID == "" {
			item.ID = uuid.NewString()
		}
		item.OrderID = order.ID
		const qItem = `INSERT INTO order_items (id, order_id, listing_id, variant_id, title, variant_name, quantity, unit_price, image_url, bundle_id, bundle_discount, position, goods_value, reservation_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`
		if _, err := tx.Exec(ctx, qItem, item.ID, item.OrderID, item.ListingID, item.VariantID, item.Title, item.VariantName, item.Quantity, item.UnitPrice, item.ImageURL, item.BundleID, item.BundleDiscount, i+1, item.GoodsValue, item.ReservationID); err != nil {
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
	const sqlQ = `SELECT ` + orderItemColumns + ` FROM order_items WHERE order_id = $1 ORDER BY position`
	return queryOrderItems(ctx, q, sqlQ, orderID)
}

func queryOrderItems(ctx context.Context, q rowQuerier, sqlQ string, arg any) ([]OrderItem, error) {
	rows, err := q.Query(ctx, sqlQ, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []OrderItem
	for rows.Next() {
		var item OrderItem
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ListingID, &item.VariantID, &item.Title, &item.VariantName, &item.Quantity, &item.UnitPrice, &item.ImageURL, &item.BundleID, &item.BundleDiscount, &item.GoodsValue, &item.ReservationID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresOrderRepository) GetOrder(ctx context.Context, id string) (Order, error) {
	q := `SELECT ` + orderColumns + ` FROM orders WHERE id = $1`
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
	q := `SELECT ` + orderColumns + ` FROM orders WHERE checkout_id = $1 ORDER BY created_at, id`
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

func (r *PostgresOrderRepository) HasMoneyPurchase(ctx context.Context, buyerID string) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM orders WHERE buyer_id = $1 AND status = $2 AND total_amount > 0)`
	var has bool
	if err := r.pool.QueryRow(ctx, q, buyerID, int32(OrderStatusCompleted)).Scan(&has); err != nil {
		return false, fmt.Errorf("has a purchase with money: %w", err)
	}
	return has, nil
}

// CodPaymentMethod is paymentv1.PaymentMethod_PAYMENT_METHOD_COD; COD orders have
// no payment deadline and are never reminded.
const CodPaymentMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)
