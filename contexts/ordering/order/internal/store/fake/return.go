package fake

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// InMemoryReturnRepository
type InMemoryReturnRepository struct {
	mu               sync.RWMutex
	returns          map[string]store.OrderReturn
	autoApproveAfter time.Duration
	autoRefundAfter  time.Duration
	orderSource      store.OrderRepository
	goodwill         map[string]store.Undo
}

func NewInMemoryReturnRepository(opts ...store.ReturnRepoOption) *InMemoryReturnRepository {
	return &InMemoryReturnRepository{
		returns:          make(map[string]store.OrderReturn),
		goodwill:         make(map[string]store.Undo),
		autoApproveAfter: store.ResolveReturnAutoApproveAfter(opts...),
		autoRefundAfter:  store.ResolveReturnAutoRefundAfter(opts...),
	}
}

func (r *InMemoryReturnRepository) SetOrderSource(src store.OrderRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orderSource = src
}

func (r *InMemoryReturnRepository) move(ret store.OrderReturn, to store.ReturnStatus) store.OrderReturn {
	ret.Status = to
	ret.UpdatedAt = time.Now()
	ret.StatusChangedAt = ret.UpdatedAt
	ret.AutoRefundAt = nil
	if to == store.ReturnStatusApproved {
		ret.AutoRefundAt = store.StampAfter(ret.UpdatedAt, r.autoRefundAfter)
	}
	r.returns[ret.ID] = ret
	return ret
}

func (r *InMemoryReturnRepository) CreateReturn(_ context.Context, ret store.OrderReturn) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	store.PrepareReturn(&ret, r.autoApproveAfter)
	r.returns[ret.ID] = ret
	return ret, nil
}

func (r *InMemoryReturnRepository) ListClosableOrders(context.Context, time.Time, int) ([]string, error) {
	return nil, nil
}

func (r *InMemoryReturnRepository) ListClosableCancelledOrders(context.Context, int) ([]string, error) {
	return nil, nil
}

func (r *InMemoryReturnRepository) OrderCancelledOf(ctx context.Context, returnID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ret, ok := r.returns[returnID]
	if !ok {
		return false, store.ErrReturnNotFound
	}
	return r.cancelled(ctx, ret.OrderID), nil
}

func (r *InMemoryReturnRepository) cancelled(ctx context.Context, orderID string) bool {
	if r.orderSource == nil {
		return false
	}
	o, err := r.orderSource.GetOrder(ctx, orderID)
	return err == nil && o.Status == store.OrderStatusCancelled
}

func (r *InMemoryReturnRepository) CloseReturns(context.Context, string, time.Time) (bool, error) {
	return false, nil
}

func (r *InMemoryReturnRepository) CreateReturnCapped(ctx context.Context, ret store.OrderReturn, now time.Time) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.orderSource == nil {
		return store.OrderReturn{}, store.ErrOrderNotFound
	}
	o, err := r.orderSource.GetOrder(ctx, ret.OrderID)
	if err != nil {
		return store.OrderReturn{}, err
	}
	if err := store.CheckReturnable(o, now); err != nil {
		return store.OrderReturn{}, err
	}
	o.FillPaid()
	reservedGoods, reservedShipping := r.reserved(ret.OrderID, "")
	goodsLeft := o.GoodsPaid - o.UndoneGoods
	amount, err := store.ReturnRemainder(ret.RefundAmount, goodsLeft+o.ShippingPaid-o.UndoneShipping, reservedGoods+reservedShipping)
	if err != nil {
		return store.OrderReturn{}, err
	}
	ret.RefundAmount = amount
	ret.GoodsAmount, ret.ShippingAmount = store.SplitClaim(amount, goodsLeft-reservedGoods)
	store.PrepareReturn(&ret, r.autoApproveAfter)
	r.returns[ret.ID] = ret
	return ret, nil
}

func (r *InMemoryReturnRepository) reserved(orderID, exceptID string, also ...store.ReturnStatus) (goods, shipping int64) {
	var largestGoods, largestShipping int64
	for _, other := range r.returns {
		if other.OrderID != orderID || other.ID == exceptID {
			continue
		}
		switch {
		case other.Status == store.ReturnStatusPending || other.Status == store.ReturnStatusApproved:
			goods, shipping = goods+other.GoodsAmount, shipping+other.ShippingAmount
		case slices.Contains(also, other.Status):
			largestGoods, largestShipping = max(largestGoods, other.GoodsAmount), max(largestShipping, other.ShippingAmount)
		}
	}
	return max(goods, largestGoods), max(shipping, largestShipping)
}

func (r *InMemoryReturnRepository) GetReturn(_ context.Context, id string) (store.OrderReturn, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	return ret, nil
}

func (r *InMemoryReturnRepository) GetReturnByOrderID(_ context.Context, orderID string) (store.OrderReturn, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, ret := range r.returns {
		if ret.OrderID == orderID {
			return ret, nil
		}
	}
	return store.OrderReturn{}, store.ErrReturnNotFound
}

func (r *InMemoryReturnRepository) filter(keep func(store.OrderReturn) bool) []store.OrderReturn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.OrderReturn
	for _, ret := range r.returns {
		if keep(ret) {
			res = append(res, ret)
		}
	}
	return res
}

func (r *InMemoryReturnRepository) ListReturnsByBuyer(_ context.Context, buyerID string) ([]store.OrderReturn, error) {
	return r.filter(func(ret store.OrderReturn) bool { return ret.BuyerID == buyerID }), nil
}

func (r *InMemoryReturnRepository) ListReturnsBySeller(_ context.Context, sellerID string) ([]store.OrderReturn, error) {
	return r.filter(func(ret store.OrderReturn) bool { return ret.SellerID == sellerID }), nil
}

func (r *InMemoryReturnRepository) ListReturnsByOrder(_ context.Context, orderID string) ([]store.OrderReturn, error) {
	res := r.filter(func(ret store.OrderReturn) bool { return ret.OrderID == orderID })
	sort.Slice(res, func(i, j int) bool {
		if !res[i].CreatedAt.Equal(res[j].CreatedAt) {
			return res[i].CreatedAt.After(res[j].CreatedAt)
		}
		return res[i].ID > res[j].ID
	})
	return res, nil
}

func (r *InMemoryReturnRepository) TransitionReturn(ctx context.Context, id string, from, to store.ReturnStatus, _ store.By, opts ...store.TransitionOption) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	if to == store.ReturnStatusApproved && r.cancelled(ctx, ret.OrderID) {
		return store.OrderReturn{}, store.ErrOrderCancelled
	}
	allowed := from == store.ReturnStatusPending && (to == store.ReturnStatusApproved || to == store.ReturnStatusRejected) ||
		from == store.ReturnStatusApproved && to == store.ReturnStatusRejected
	if ret.Status != from || !allowed {
		return store.OrderReturn{}, store.ErrReturnStatusConflict
	}
	if to == store.ReturnStatusRejected {
		ret.RejectReason = store.ResolveRejectReason(opts...)
	}
	return r.move(ret, to), nil
}

func (r *InMemoryReturnRepository) RefundReturn(ctx context.Context, id string, by store.By) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	if r.cancelled(ctx, ret.OrderID) {
		return store.OrderReturn{}, store.ErrOrderCancelled
	}
	if ret.Status != store.ReturnStatusApproved {
		return store.OrderReturn{}, store.ErrReturnStatusConflict
	}
	return r.decide(ctx, ret, by.Role)
}

func (r *InMemoryReturnRepository) RuleReturn(ctx context.Context, id string) (store.OrderReturn, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, false, store.ErrReturnNotFound
	}
	if ret.Status == store.ReturnStatusRefundDecided {
		return ret, false, nil
	}
	if r.cancelled(ctx, ret.OrderID) {
		return store.OrderReturn{}, false, store.ErrOrderCancelled
	}
	if ret.Status == store.ReturnStatusRejected {
		if r.orderSource != nil {
			o, err := r.orderSource.GetOrder(ctx, ret.OrderID)
			if err != nil {
				return store.OrderReturn{}, false, err
			}
			o.FillPaid()
			reservedGoods, reservedShipping := r.reserved(ret.OrderID, id)
			goodsLeft := o.GoodsPaid - o.UndoneGoods
			if _, err := store.ReturnRemainder(0, goodsLeft+o.ShippingPaid-o.UndoneShipping, reservedGoods+reservedShipping); err != nil {
				return store.OrderReturn{}, false, err
			}
			ret.GoodsAmount, ret.ShippingAmount = store.SplitClaim(ret.RefundAmount, goodsLeft-reservedGoods)
		}
	}
	ret, err := r.decide(ctx, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
	return ret, err == nil, err
}

func (r *InMemoryReturnRepository) decide(ctx context.Context, before store.OrderReturn, actor orderv1.UndoActor) (store.OrderReturn, error) {
	var undo *store.Undo
	if r.orderSource != nil {
		o, err := r.orderSource.GetOrder(ctx, before.OrderID)
		if err != nil {
			return store.OrderReturn{}, err
		}
		o.FillPaid()
		reservedGoods, reservedShipping := r.reserved(before.OrderID, before.ID)
		d, err := store.PlanUndo(o, store.UndoAsk{Actor: actor, Return: &before},
			store.Before{ReservedGoods: reservedGoods, ReservedShipping: reservedShipping, GoodsClosed: r.goodsClosed(o.ID)})
		if err != nil {
			return store.OrderReturn{}, err
		}
		undo = &d.Undo
		if src, ok := r.orderSource.(interface{ AddUndone(string, int64, int64) }); ok {
			src.AddUndone(o.ID, undo.Goods, undo.Shipping)
		}
	}
	before.Undo = undo
	return r.move(before, store.ReturnStatusRefundDecided), nil
}

func (r *InMemoryReturnRepository) goodsClosed(orderID string) bool {
	for _, u := range r.goodwill {
		if u.OrderID == orderID && u.AllGoodsUndone {
			return true
		}
	}
	for _, ret := range r.returns {
		if ret.OrderID == orderID && ret.Undo != nil && ret.Undo.AllGoodsUndone {
			return true
		}
	}
	return false
}

func (r *InMemoryReturnRepository) RefundGoodwill(ctx context.Context, orderID string, by store.By, g store.Goodwill, _ time.Time) (store.Undo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.orderSource == nil {
		return store.Undo{}, store.ErrOrderNotFound
	}
	o, err := r.orderSource.GetOrder(ctx, orderID)
	if err != nil {
		return store.Undo{}, err
	}
	o.FillPaid()
	if applied, ok := r.goodwill[g.UndoID()]; ok {
		if g.Repeats(applied, o.ID) {
			return applied, nil
		}
		return store.Undo{}, store.ErrRefundIDTaken
	}
	var rejected []store.ReturnStatus
	if o.PaidAt == nil {
		rejected = []store.ReturnStatus{store.ReturnStatusRejected}
	}
	reservedGoods, reservedShipping := r.reserved(o.ID, "", rejected...)
	if err := store.CheckGoodwill(o, g, reservedGoods, reservedShipping); err != nil {
		return store.Undo{}, err
	}
	ask := store.UndoAsk{Actor: by.Role, ByID: by.ID, Goodwill: &g}
	if o.PaidAt == nil {
		claim := g.Claim(o)
		ask.Return = &claim
	}
	d, err := store.PlanUndo(o, ask, store.Before{ReservedGoods: reservedGoods, ReservedShipping: reservedShipping, GoodsClosed: r.goodsClosed(o.ID)})
	if err != nil {
		return store.Undo{}, err
	}
	if store.LeavesNothingToShip(o, d) {
		return store.Undo{}, store.ErrCancelInstead
	}
	u := d.Undo
	if ask.Return != nil {
		claim := *ask.Return
		claim.Undo = &u
		r.returns[claim.ID] = claim
	}
	r.goodwill[u.ID] = u
	if src, ok := r.orderSource.(interface{ AddUndone(string, int64, int64) }); ok {
		src.AddUndone(o.ID, u.Goods, u.Shipping)
	}
	return u, nil
}

func (r *InMemoryReturnRepository) ReportCashPaid(_ context.Context, id string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES)
}

func (r *InMemoryReturnRepository) ConfirmCash(_ context.Context, id string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
}

func (r *InMemoryReturnRepository) CloseCash(_ context.Context, id, _ string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
}

func (r *InMemoryReturnRepository) FinishReportedCash(_ context.Context, id string) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
}

func (r *InMemoryReturnRepository) ListReportedCash(_ context.Context, before time.Time, limit int) ([]string, error) {
	res := r.filter(func(ret store.OrderReturn) bool {
		return ret.Undo != nil && ret.Undo.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID &&
			!ret.Undo.MoneyStateAt.After(before)
	})
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })
	ids := make([]string, 0, len(res))
	for _, ret := range res[:min(limit, len(res))] {
		ids = append(ids, ret.ID)
	}
	return ids, nil
}

func (r *InMemoryReturnRepository) moveCash(id string, to orderv1.UndoMoneyState, from ...orderv1.UndoMoneyState) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	if ret.Undo != nil && ret.Undo.MoneyState == to {
		return ret, nil
	}
	if ret.Undo == nil || !slices.Contains(from, ret.Undo.MoneyState) {
		return store.OrderReturn{}, store.ErrReturnStatusConflict
	}
	u, now := *ret.Undo, time.Now()
	u.MoneyState, u.MoneyStateAt = to, now
	if to == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
		u.CashReportedAt = &now
	}
	ret.Undo, ret.UpdatedAt = &u, now
	r.returns[id] = ret
	return ret, nil
}

type cancelUndoSource interface {
	owedCancelUndos() []store.Undo
	clearCancelXuOwed(string)
}

func (r *InMemoryReturnRepository) ListXuOwed(_ context.Context, afterID string, limit int) ([]store.Undo, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var all []store.Undo
	for _, u := range r.goodwill {
		all = append(all, u)
	}
	for _, ret := range r.returns {
		if ret.Undo != nil && ret.Undo.Kind == orderv1.UndoKind_UNDO_KIND_RETURN {
			all = append(all, *ret.Undo)
		}
	}
	if src, ok := r.orderSource.(cancelUndoSource); ok {
		all = append(all, src.owedCancelUndos()...)
	}
	all = slices.DeleteFunc(all, func(u store.Undo) bool { return !u.XuOwed || u.ID <= afterID })
	slices.SortFunc(all, func(a, b store.Undo) int { return strings.Compare(a.ID, b.ID) })
	return all[:min(limit, len(all))], nil
}

func (r *InMemoryReturnRepository) ClearXuOwed(_ context.Context, undoID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.goodwill[undoID]; ok {
		u.XuOwed = false
		r.goodwill[undoID] = u
	}
	for id, ret := range r.returns {
		if ret.Undo != nil && ret.Undo.ID == undoID {
			u := *ret.Undo
			u.XuOwed = false
			ret.Undo = &u
			r.returns[id] = ret
		}
	}
	if src, ok := r.orderSource.(cancelUndoSource); ok {
		src.clearCancelXuOwed(undoID)
	}
	return nil
}

// ListAutoApprovable: PENDING returns with auto_approve_at <= now, oldest first.
func (r *InMemoryReturnRepository) ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	return r.due(ctx, store.ReturnStatusPending, now, limit, func(ret store.OrderReturn) *time.Time { return ret.AutoApproveAt }), nil
}

func (r *InMemoryReturnRepository) ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	return r.due(ctx, store.ReturnStatusApproved, now, limit, func(ret store.OrderReturn) *time.Time { return ret.AutoRefundAt }), nil
}

func (r *InMemoryReturnRepository) due(ctx context.Context, status store.ReturnStatus, now time.Time, limit int, deadline func(store.OrderReturn) *time.Time) []store.OrderReturn {
	res := r.filter(func(ret store.OrderReturn) bool {
		at := deadline(ret)
		return ret.Status == status && at != nil && !at.After(now) && !r.cancelled(ctx, ret.OrderID)
	})
	sort.Slice(res, func(i, j int) bool {
		if a, b := deadline(res[i]), deadline(res[j]); !a.Equal(*b) {
			return a.Before(*b)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res
}
