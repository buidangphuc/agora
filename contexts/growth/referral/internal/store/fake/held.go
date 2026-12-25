package fake

import (
	"context"
	"sort"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func (r *InMemoryReferralRepo) hold(rw *store.Reward, limits store.HoldLimits) bool {
	review := r.reviews[rw.ID]
	if review.Resolution != "" {
		return false
	}
	facts := store.HoldFacts{
		ReferrerID: rw.ReferrerID, SellerID: review.SellerID, OrderTotal: &review.OrderTotal, RewardXU: rw.AmountXU,
		RegisteredAt: r.accounts[rw.RefereeID],
	}
	for _, other := range r.rewards {
		seen := r.reviews[other.ID]
		if other.ReferrerID != rw.ReferrerID || seen.SellerID == "" || (other.Status == store.RewardVoid && seen.Resolution != store.ResolutionVoid) {
			continue
		}
		facts.KnownShopOrders++
		if seen.SellerID == review.SellerID {
			facts.ShopOrders++
		}
	}
	for _, ref := range r.referrals {
		if at, ok := r.accounts[ref.RefereeID]; ok && ref.ReferrerID == rw.ReferrerID {
			facts.Registrations = append(facts.Registrations, at)
		}
	}
	review.Signals = store.HoldSignals(facts, limits)
	if len(review.Signals) == 0 {
		return false
	}
	rw.Status = store.RewardHeld
	return true
}

func (r *InMemoryReferralRepo) heldReward(rw *store.Reward) store.HeldReward {
	out := *r.reviews[rw.ID]
	out.ID, out.ReferrerID, out.RefereeID, out.OrderID = rw.ID, rw.ReferrerID, rw.RefereeID, rw.OrderID
	out.AmountXU, out.Status, out.CreatedAt = rw.AmountXU, rw.Status, rw.CreatedAt
	return out
}

func (r *InMemoryReferralRepo) ListHeldRewards(_ context.Context, status string, limit, offset int) ([]store.HeldReward, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []store.HeldReward
	for _, rw := range r.rewards {
		if held := r.heldReward(rw); held.Status == status && len(held.Signals) > 0 {
			all = append(all, held)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], int64(len(all)), nil
}

func (r *InMemoryReferralRepo) reward(id string) *store.Reward {
	for _, rw := range r.rewards {
		if rw.ID == id {
			return rw
		}
	}
	return nil
}

func (r *InMemoryReferralRepo) GetHeldReward(_ context.Context, id string) (store.HeldReward, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rw := r.reward(id)
	if rw == nil {
		return store.HeldReward{}, store.ErrRewardNotFound
	}
	return r.heldReward(rw), nil
}

func (r *InMemoryReferralRepo) ResolveHeldReward(_ context.Context, in store.ResolveInput) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.erased[in.AdminID] {
		return store.ErrUserErased
	}
	rw := r.reward(in.RewardID)
	if rw == nil {
		return store.ErrRewardNotFound
	}
	if rw.Status != store.RewardHeld {
		return store.ErrRewardNotHeld
	}
	rw.Status = store.RewardVoid
	if in.Resolution == store.ResolutionRelease {
		rw.Status = store.RewardPending
	}
	at := in.At
	review := r.reviews[in.RewardID]
	review.Resolution, review.ResolvedBy, review.ResolvedAt, review.Note = in.Resolution, in.AdminID, &at, in.Note
	return nil
}
