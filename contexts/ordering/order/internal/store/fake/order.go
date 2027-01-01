package fake

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type sellerBan struct {
	banned    bool
	changedAt time.Time
}

// InMemoryOrderRepository for unit tests
type InMemoryOrderRepository struct {
	moneyBuyers  map[string]bool
	mu           sync.RWMutex
	orders       map[string]store.Order
	flashOwed    map[string]bool
	cancelUndos  map[string]store.Undo
	answered     map[string]int32
	noFlashHold  map[string]bool
	bans         map[string]sellerBan
	returnSource store.ReturnRepository
	ships        *InMemoryShipmentRepository

	autoCompleteAfter, returnWindow, shipByAfter time.Duration
}

func NewInMemoryOrderRepository(opts ...store.OrderRepoOption) *InMemoryOrderRepository {
	return NewInMemoryOrderRepositoryWith(NewInMemoryShipmentRepository(), opts...)
}

func NewInMemoryOrderRepositoryWith(ships *InMemoryShipmentRepository, opts ...store.OrderRepoOption) *InMemoryOrderRepository {
	cfg := store.ResolveOrderOptions(opts...)
	return &InMemoryOrderRepository{
		ships:             ships,
		orders:            make(map[string]store.Order),
		flashOwed:         make(map[string]bool),
		cancelUndos:       make(map[string]store.Undo),
		answered:          make(map[string]int32),
		noFlashHold:       make(map[string]bool),
		bans:              make(map[string]sellerBan),
		autoCompleteAfter: cfg.AutoCompleteAfter, returnWindow: cfg.ReturnWindow, shipByAfter: cfg.ShipByAfter,
	}
}

func (r *InMemoryOrderRepository) CreateOrder(_ context.Context, order store.Order) (store.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if order.ID == "" {
		order.ID = uuid.NewString()
	}
	if order.Currency == "" {
		order.Currency = "VND"
	}
	if order.Status == 0 {
		order.Status = store.OrderStatusPending
	}
	order.CreatedAt = time.Now().Round(0)
	order.UpdatedAt = time.Now()
	order.FillPaid()
	for i := range order.Items {
		if order.Items[i].ID == "" {
			order.Items[i].ID = uuid.NewString()
		}
		order.Items[i].OrderID = order.ID
	}
	r.orders[order.ID] = order
	return order, nil
}

func (r *InMemoryOrderRepository) GetOrder(_ context.Context, id string) (store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	o, ok := r.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	return o, nil
}

func (r *InMemoryOrderRepository) ListBuyerOrders(_ context.Context, buyerID string, statusFilter int32) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if o.BuyerID == buyerID {
			if statusFilter == 0 || int32(o.Status) == statusFilter {
				res = append(res, o)
			}
		}
	}
	return res, nil
}

func (r *InMemoryOrderRepository) SetMoneyPurchase(buyerID string, bought bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.moneyBuyers == nil {
		r.moneyBuyers = map[string]bool{}
	}
	r.moneyBuyers[buyerID] = bought
}

func (r *InMemoryOrderRepository) HasMoneyPurchase(_ context.Context, buyerID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.moneyBuyers[buyerID] {
		return true, nil
	}
	for _, o := range r.orders {
		if o.BuyerID == buyerID && o.Status == store.OrderStatusCompleted && o.TotalAmount > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (r *InMemoryOrderRepository) HasCompletedOrder(_ context.Context, buyerID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, o := range r.orders {
		if o.BuyerID == buyerID && o.Status == store.OrderStatusCompleted {
			return true, nil
		}
	}
	return false, nil
}

func (r *InMemoryOrderRepository) ListSellerOrders(_ context.Context, sellerID string, f store.SellerOrdersFilter) (store.SellerOrdersResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res store.SellerOrdersResult
	q := strings.ToLower(f.Query)
	byStatus := map[store.OrderStatus]int64{}
	var matched []store.Order
	for _, o := range r.orders {
		if o.SellerID != sellerID {
			continue
		}
		if q != "" {
			hit := strings.HasPrefix(strings.ToLower(o.ID), q)
			for _, it := range o.Items {
				if strings.Contains(strings.ToLower(it.Title), q) {
					hit = true
				}
			}
			if !hit {
				continue
			}
		}
		byStatus[o.Status]++
		if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, o.Status) {
			continue
		}
		matched = append(matched, o)
	}
	for _, st := range []store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid, store.OrderStatusShipped, store.OrderStatusCompleted, store.OrderStatusCancelled} {
		res.Counts = append(res.Counts, store.StatusCount{Status: st, Count: byStatus[st]})
	}
	res.Total = int64(len(matched))
	sort.Slice(matched, func(i, j int) bool {
		if !matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].CreatedAt.After(matched[j].CreatedAt)
		}
		return matched[i].ID > matched[j].ID
	})
	if f.Paged {
		if c := f.Cursor; c != nil {
			var rest []store.Order
			for _, o := range matched {
				if o.CreatedAt.Before(c.CreatedAt) || (o.CreatedAt.Equal(c.CreatedAt) && o.ID < c.ID) {
					rest = append(rest, o)
				}
			}
			matched = rest
		}
		size := store.SellerPageSize(f.PageSize)
		if len(matched) > size {
			matched = matched[:size]
			last := matched[size-1]
			res.Next = &store.SellerOrdersCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
	}
	res.Orders = matched
	return res, nil
}

func (r *InMemoryOrderRepository) ListOrdersByCheckout(_ context.Context, checkoutID string) ([]store.Order, error) {
	if checkoutID == "" {
		return nil, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if o.CheckoutID == checkoutID {
			res = append(res, o)
		}
	}
	return res, nil
}

func (r *InMemoryOrderRepository) UpdateOrderStatusFrom(_ context.Context, id string, to store.OrderStatus, allowedFrom []store.OrderStatus, trackingNumber string, opts ...store.StatusOption) (store.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.updateStatusLocked(id, to, allowedFrom, trackingNumber, store.ResolveStatusOptions(opts...))
}

func (r *InMemoryOrderRepository) updateStatusLocked(id string, to store.OrderStatus, allowedFrom []store.OrderStatus, trackingNumber string, cfg store.StatusSettings) (store.Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	allowed := false
	for _, st := range allowedFrom {
		if o.Status == st {
			allowed = true
			break
		}
	}
	if !allowed {
		return store.Order{}, store.ErrStatusConflict
	}
	if to == store.OrderStatusShipped && o.Status == store.OrderStatusPending && o.PaymentMethod != store.CodPaymentMethod && o.PaymentMethod != 0 {
		return store.Order{}, store.ErrStatusConflict
	}
	if to == store.OrderStatusCompleted && o.DeliveredAt == nil ||
		to == store.OrderStatusCancelled && o.Status == store.OrderStatusShipped && o.DeliveredAt != nil ||
		cfg.ParcelCode != "" && o.TrackingNumber != cfg.ParcelCode ||
		hangsTooShort(o, to, cfg.CancelReason) {
		return store.Order{}, store.ErrStatusConflict
	}
	o.Status = to
	if trackingNumber != "" {
		o.TrackingNumber = trackingNumber
	}
	o.UpdatedAt = time.Now()
	if to == store.OrderStatusCancelled {
		o.CancelReason = cfg.CancelReason
		if !r.noFlashHold[id] {
			r.flashOwed[id] = true
			o.FlashReleaseOwed = true
		}
	}
	if to == store.OrderStatusPaid {
		paidAt := o.UpdatedAt
		o.PaidAt = &paidAt
		o.ShipBy = store.StampAfter(paidAt, r.shipByAfter)
	}
	if to == store.OrderStatusShipped {
		shippedAt := o.UpdatedAt
		o.ShippedAt = &shippedAt
		o.AutoCompleteAt = nil
	}
	if to == store.OrderStatusCompleted {
		completedAt := o.UpdatedAt
		o.CompletedAt = &completedAt
		o.AutoCompleteAt = nil
		o.ReturnWindowEndsAt = store.StampAfter(completedAt, r.returnWindow)
		o.CompletedBy = cfg.CompletedBy
	}
	if o.VoucherCode != "" || o.PlatformVoucherCode != "" {
		switch {
		case to == store.OrderStatusPaid:
			o.VoucherSettleState = store.VoucherSettleCommit
		case to == store.OrderStatusCompleted && (o.PaymentMethod == store.CodPaymentMethod || o.PaymentMethod == 0):
			o.VoucherSettleState = store.VoucherSettleCommit
		case to == store.OrderStatusCancelled:
			o.VoucherSettleState = store.VoucherSettleRelease
		}
	}
	r.orders[id] = o
	if to == store.OrderStatusCancelled {
		d, err := store.PlanUndo(o, store.UndoAsk{Actor: store.CancelActor(o.CancelReason), ByID: cfg.CancelBy, BorneBy: cfg.CancelBearer}, store.Before{})
		if err != nil {
			return store.Order{}, err
		}
		r.cancelUndos[d.Undo.ID] = d.Undo
		o.CancelUndo = &d.Undo
	}
	return o, nil
}

func (r *InMemoryOrderRepository) ApplyUndoAnswer(_ context.Context, a store.UndoAnswer, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.cancelUndos[a.UndoID]
	if !ok || u.OrderID != a.OrderID {
		return false, store.ErrUndoNotFound
	}
	if a.Version <= r.answered[a.UndoID] {
		return false, nil
	}
	r.answered[a.UndoID] = a.Version
	if state := store.MoneyStateAfter(u.Channel, u.MoneyState, a.Transfer); state != u.MoneyState {
		u.MoneyState, u.MoneyStateAt = state, now
		r.cancelUndos[a.UndoID] = u
	}
	return true, nil
}

func (r *InMemoryOrderRepository) AskUndosAgain(context.Context, time.Time, int) (int, error) {
	return 0, nil
}

func (r *InMemoryOrderRepository) GetUndoState(_ context.Context, undoID string) (store.UndoState, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.cancelUndos[undoID]
	if !ok {
		return store.UndoState{}, store.ErrUndoNotFound
	}
	return store.UndoState{ID: u.ID, OrderID: u.OrderID, Booking: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING}, nil
}

func (r *InMemoryOrderRepository) RetryUndo(context.Context, string, store.By, time.Time) (paymentv1.UndoBookingState, error) {
	return paymentv1.UndoBookingState_UNDO_BOOKING_STATE_UNSPECIFIED, store.ErrUndoNotRepeatable
}

func (r *InMemoryOrderRepository) owedCancelUndos() []store.Undo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Undo
	for _, u := range r.cancelUndos {
		if u.XuOwed {
			res = append(res, u)
		}
	}
	return res
}

func (r *InMemoryOrderRepository) clearCancelXuOwed(undoID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.cancelUndos[undoID]; ok {
		u.XuOwed = false
		r.cancelUndos[undoID] = u
	}
}

func (r *InMemoryOrderRepository) ListVoucherUnsettled(_ context.Context, after store.VoucherSettleCursor, limit int) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if o.VoucherSettleState == store.VoucherSettleNone {
			continue
		}
		if o.UpdatedAt.Before(after.UpdatedAt) || (o.UpdatedAt.Equal(after.UpdatedAt) && o.ID <= after.ID) {
			continue
		}
		res = append(res, o)
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].UpdatedAt.Equal(res[j].UpdatedAt) {
			return res[i].UpdatedAt.Before(res[j].UpdatedAt)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res, nil
}

func (r *InMemoryOrderRepository) ClearVoucherSettleState(_ context.Context, id string, expected int32) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok || o.VoucherSettleState != expected {
		return false, nil
	}
	o.VoucherSettleState = store.VoucherSettleNone
	r.orders[id] = o
	return true, nil
}

func (r *InMemoryOrderRepository) ListFlashReleaseOwed(_ context.Context, cancelledBefore time.Time, after store.OwedReleaseCursor, limit int) ([]store.Order, error) {
	return r.listOwed(func(o store.Order) bool { return r.flashOwed[o.ID] }, cancelledBefore, after, limit), nil
}

func (r *InMemoryOrderRepository) listOwed(owes func(store.Order) bool, cancelledBefore time.Time, after store.OwedReleaseCursor, limit int) []store.Order {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if !owes(o) || o.UpdatedAt.After(cancelledBefore) || o.UpdatedAt.Before(after.UpdatedAt) || (o.UpdatedAt.Equal(after.UpdatedAt) && o.ID <= after.ID) {
			continue
		}
		res = append(res, o)
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].UpdatedAt.Equal(res[j].UpdatedAt) {
			return res[i].UpdatedAt.Before(res[j].UpdatedAt)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res
}

func (r *InMemoryOrderRepository) ClearFlashReleaseOwed(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.flashOwed, id)
	if o, ok := r.orders[id]; ok {
		o.FlashReleaseOwed = false
		r.orders[id] = o
	}
	return nil
}

// SetReturnSource lets the in-memory order store evaluate the blocking-return
// rule of ListAutoCompletable (the Postgres store does it in SQL).
func (r *InMemoryOrderRepository) SetReturnSource(src store.ReturnRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.returnSource = src
}

// ListAutoCompletable: delivered SHIPPED orders with auto_complete_at <= now and no blocking
// return (PENDING, or APPROVED when the order has paid_at), oldest deadline first.
func (r *InMemoryOrderRepository) ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]store.Order, error) {
	r.mu.RLock()
	var due []store.Order
	for _, o := range r.orders {
		if o.Status == store.OrderStatusShipped && o.DeliveredAt != nil && o.AutoCompleteAt != nil && !o.AutoCompleteAt.After(now) {
			due = append(due, o)
		}
	}
	src := r.returnSource
	r.mu.RUnlock()
	sort.Slice(due, func(i, j int) bool {
		if !due[i].AutoCompleteAt.Equal(*due[j].AutoCompleteAt) {
			return due[i].AutoCompleteAt.Before(*due[j].AutoCompleteAt)
		}
		return due[i].ID < due[j].ID
	})
	var res []store.Order
	for _, o := range due {
		if limit > 0 && len(res) >= limit {
			break
		}
		if src != nil {
			rets, err := src.ListReturnsByOrder(ctx, o.ID)
			if err != nil {
				return nil, err
			}
			blocked := false
			for _, ret := range rets {
				if ret.Status == store.ReturnStatusPending || (ret.Status == store.ReturnStatusApproved && o.PaidAt != nil) {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
		}
		res = append(res, o)
	}
	return res, nil
}

func (r *InMemoryOrderRepository) FindReminderDue(_ context.Context, now time.Time, before time.Duration, limit int) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if o.Status != store.OrderStatusPending || o.PaymentMethod == store.CodPaymentMethod || o.PaymentDueAt == nil ||
			o.TotalAmount <= 0 || o.PaymentReminderSentAt != nil || r.bans[o.SellerID].banned {
			continue
		}
		due := *o.PaymentDueAt
		if due.Add(-before).After(now) || !due.After(now) {
			continue
		}
		res = append(res, o)
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].PaymentDueAt.Equal(*res[j].PaymentDueAt) {
			return res[i].PaymentDueAt.Before(*res[j].PaymentDueAt)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res, nil
}

func (r *InMemoryOrderRepository) SetSellerBanned(_ context.Context, sellerID string, banned bool, changedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur, ok := r.bans[sellerID]; !ok || cur.changedAt.Before(changedAt) {
		r.bans[sellerID] = sellerBan{banned: banned, changedAt: changedAt}
	}
	return nil
}

func (r *InMemoryOrderRepository) ListCancellableOfBannedSellers(_ context.Context, limit int) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if r.bans[o.SellerID].banned && (o.Status == store.OrderStatusPending || o.Status == store.OrderStatusPaid) {
			res = append(res, o)
		}
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].CreatedAt.Equal(res[j].CreatedAt) {
			return res[i].CreatedAt.Before(res[j].CreatedAt)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res, nil
}

func (r *InMemoryOrderRepository) FindExpired(_ context.Context, now time.Time, limit int) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if o.Status != store.OrderStatusPending || o.PaymentMethod == store.CodPaymentMethod || o.PaymentDueAt == nil ||
			!o.PaymentDueAt.Before(now) {
			continue
		}
		res = append(res, o)
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].PaymentDueAt.Equal(*res[j].PaymentDueAt) {
			return res[i].PaymentDueAt.Before(*res[j].PaymentDueAt)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res, nil
}

func (r *InMemoryOrderRepository) MarkReminderSent(_ context.Context, id string, now time.Time) (store.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	if o.Status != store.OrderStatusPending || o.PaymentReminderSentAt != nil {
		return store.Order{}, store.ErrStatusConflict
	}
	sent := now
	o.PaymentReminderSentAt = &sent
	r.orders[id] = o
	return o, nil
}

// AddUndone counts an undo on the order, as the decision does in the database.
func (r *InMemoryOrderRepository) AddUndone(orderID string, goods, shipping int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if o, ok := r.orders[orderID]; ok {
		o.UndoneGoods, o.UndoneShipping = o.UndoneGoods+goods, o.UndoneShipping+shipping
		r.orders[orderID] = o
	}
}

func hangsTooShort(o store.Order, to store.OrderStatus, reason int32) bool {
	if to != store.OrderStatusCancelled || o.Status != store.OrderStatusShipped ||
		orderv1.CancelReason(reason) != orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL {
		return false
	}
	since := o.UpdatedAt
	if o.ShippedAt != nil {
		since = *o.ShippedAt
	}
	return time.Since(since) <= store.HangsAfter
}

func (r *InMemoryOrderRepository) MarkDelivered(_ context.Context, orderID, code string, at time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[orderID]
	if !ok || code == "" || o.TrackingNumber != code || o.DeliveredAt != nil ||
		o.Status != store.OrderStatusShipped && o.Status != store.OrderStatusCompleted {
		return false, nil
	}
	o.DeliveredAt, o.UpdatedAt = &at, time.Now()
	if o.Status == store.OrderStatusShipped {
		from := at
		if from.Before(o.UpdatedAt) {
			from = o.UpdatedAt
		}
		o.AutoCompleteAt = store.StampAfter(from, r.autoCompleteAfter)
	}
	r.orders[orderID] = o
	return true, nil
}
