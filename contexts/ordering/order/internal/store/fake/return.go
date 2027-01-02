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
	holds            map[string]store.Holds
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
	ask := store.AskOfClaim(ret)
	if err := ask.CheckContent(); err != nil {
		return store.OrderReturn{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.input(ctx, ret.OrderID)
	if err != nil {
		return store.OrderReturn{}, err
	}
	if made, ok, err := in.Repeated(ask); ok || err != nil {
		return made, err
	}
	claim, err := store.PlanClaim(in, ask, now)
	if err != nil {
		return store.OrderReturn{}, err
	}
	ret.RefundAmount, ret.GoodsAmount, ret.ShippingAmount, ret.Lines = claim.RefundAmount, claim.GoodsAmount, claim.ShippingAmount, claim.Lines
	store.PrepareReturn(&ret, r.autoApproveAfter)
	r.returns[ret.ID] = ret
	return ret, nil
}

func (r *InMemoryReturnRepository) input(ctx context.Context, orderID string) (store.UndoInput, error) {
	if r.orderSource == nil {
		return store.UndoInput{}, store.ErrOrderNotFound
	}
	o, err := r.orderSource.GetOrder(ctx, orderID)
	if err != nil {
		return store.UndoInput{}, err
	}
	o.FillPaid()
	in := store.UndoInput{Order: o}
	seen := map[string]bool{}
	add := func(u store.Undo) {
		if u.OrderID == orderID && !seen[u.ID] {
			seen[u.ID] = true
			in.Undos = append(in.Undos, u)
		}
	}
	for _, ret := range r.returns {
		if ret.OrderID == orderID {
			in.Claims = append(in.Claims, ret)
			if ret.Undo != nil {
				add(*ret.Undo)
			}
		}
	}
	for _, u := range r.goodwill {
		add(u)
	}
	for i := range in.Claims {
		h := r.holds[in.Claims[i].ID]
		in.Claims[i].Holds, in.Claims[i].Disputed = h, h.Shown()
		if in.Claims[i].Undo != nil {
			u := *in.Claims[i].Undo
			u.Holds, u.Disputed = h, h.Shown()
			in.Claims[i].Undo = &u
		}
	}
	for i := range in.Undos {
		h := r.holds[in.Undos[i].ReturnID]
		in.Undos[i].Holds, in.Undos[i].Disputed = h, h.Shown()
	}
	return in, nil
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
	if to == store.ReturnStatusRejected && r.orderSource != nil {
		if err := r.extendDisputes(ctx, ret.OrderID, id); err != nil {
			return store.OrderReturn{}, err
		}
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
	return r.decide(ctx, ret, by.Role, nil)
}

func (r *InMemoryReturnRepository) decide(ctx context.Context, before store.OrderReturn, actor orderv1.UndoActor, dec *store.RefundDecision) (store.OrderReturn, error) {
	var undo *store.Undo
	if r.orderSource != nil {
		in, err := r.input(ctx, before.OrderID)
		if err != nil {
			return store.OrderReturn{}, err
		}
		var award store.ClaimAward
		if dec != nil {
			award = dec.Award
		} else if before.Status == store.ReturnStatusRejected {
			if award, err = store.PlanRuling(in, before); err != nil {
				return store.OrderReturn{}, err
			}
		} else {
			award = store.FullAward(in, before, actor)
		}
		d, err := store.PlanDecision(in, store.UndoAsk{Actor: actor, Return: &before, Award: &award})
		if err != nil {
			return store.OrderReturn{}, err
		}
		undo = &d.Undo
		if dec != nil && dec.Awarded > 0 {
			undo.AwardedValue = max(dec.Awarded, undo.Value)
		}
		if src, ok := r.orderSource.(interface{ AddUndone(string, int64, int64) }); ok {
			src.AddUndone(in.Order.ID, undo.Goods, undo.Shipping)
		}
	}
	before.Undo = undo
	return r.move(before, store.ReturnStatusRefundDecided), nil
}

func (r *InMemoryReturnRepository) RefundGoodwill(ctx context.Context, orderID string, by store.By, g store.Goodwill, now time.Time) (store.Undo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.input(ctx, orderID)
	if err != nil {
		return store.Undo{}, err
	}
	if applied, ok := r.goodwill[g.UndoID()]; ok {
		if g.Repeats(applied, in.Order.ID) {
			return applied, nil
		}
		return store.Undo{}, store.ErrRefundIDTaken
	}
	d, claim, err := store.PlanGoodwill(in, by.Role, g, now)
	if err != nil {
		return store.Undo{}, err
	}
	u := d.Undo
	if claim != nil {
		made := *claim
		made.Undo = &u
		r.returns[made.ID] = made
	}
	r.goodwill[u.ID] = u
	if src, ok := r.orderSource.(interface{ AddUndone(string, int64, int64) }); ok {
		src.AddUndone(in.Order.ID, u.Goods, u.Shipping)
	}
	return u, nil
}

func (r *InMemoryReturnRepository) ReportCashPaid(_ context.Context, id string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
}

func (r *InMemoryReturnRepository) ConfirmCash(_ context.Context, id string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
}

func (r *InMemoryReturnRepository) CloseCash(_ context.Context, id string, _ orderv1.CaseCloseReason, _ string, _ store.By) (store.OrderReturn, error) {
	return r.moveCash(id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
}

func (r *InMemoryReturnRepository) FinishReportedCash(_ context.Context, id string) (store.OrderReturn, error) {
	return r.moveCashAs(id, true, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
}

func (r *InMemoryReturnRepository) ListReportedCash(_ context.Context, now time.Time, limit int) ([]string, error) {
	before := now.Add(-store.CashAnswerWindow)
	res := r.filter(func(ret store.OrderReturn) bool {
		return ret.Undo != nil && ret.Undo.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID &&
			!ret.Undo.MoneyStateAt.After(before) &&
			store.CashHeld(ret.Holds, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, true, now) == nil
	})
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })
	ids := make([]string, 0, len(res))
	for _, ret := range res[:min(limit, len(res))] {
		ids = append(ids, ret.ID)
	}
	return ids, nil
}

func (r *InMemoryReturnRepository) moveCash(id string, to orderv1.UndoMoneyState, from ...orderv1.UndoMoneyState) (store.OrderReturn, error) {
	return r.moveCashAs(id, false, to, from...)
}

func (r *InMemoryReturnRepository) moveCashAs(id string, sweep bool, to orderv1.UndoMoneyState, from ...orderv1.UndoMoneyState) (store.OrderReturn, error) {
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
	if err := store.CashHeld(r.holds[id], to, sweep, now); err != nil {
		return store.OrderReturn{}, err
	}
	if len(r.holds[id]) > 0 {
		r.holds[id] = store.CashEndedHolds(r.holds[id], to, now)
	}
	ret.Holds, ret.Disputed = r.holds[id], r.holds[id].Shown()
	u.Holds, u.Disputed = ret.Holds, ret.Disputed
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
