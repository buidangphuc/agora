package subscription

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/refusal"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

type PaymentCharger interface {
	ChargeSellerFee(ctx context.Context, sellerID string, amount int64, referenceID string) (created bool, err error)
	SellerFeeBooked(ctx context.Context, sellerID, referenceID string) (booked bool, err error)
}

type Repository interface {
	store.SubscriptionRepository
	WithSellerLock(ctx context.Context, sellerID string, fn func(ctx context.Context, tx store.SubscriptionTx) error) error
	ListDueForRenewal(ctx context.Context, now time.Time, limit int) ([]store.SellerSubscription, error)
}

const (
	failedPrecondition = "FailedPrecondition"
	maxSubscribeRounds = 3
)

var (
	ErrInsufficientBalance = errors.New("insufficient withdrawable balance")
	ErrPaymentUnavailable  = errors.New("payment service unavailable")
	ErrNoPaidPlan          = errors.New("seller has no paid plan")
)

func (s *Service) WithPayment(p PaymentCharger) *Service {
	s.payment = p
	return s
}

func ChargeKey(subID string, seq int64, planID string) string {
	return fmt.Sprintf("sub:%s:%d:%s", subID, seq, planID)
}

func (s *Service) Charge(ctx context.Context, sellerID string, amount int64, key string) error {
	if s.payment == nil {
		return ErrPaymentUnavailable
	}
	return Charge(ctx, s.payment, sellerID, amount, key)
}

func Charge(ctx context.Context, p PaymentCharger, sellerID string, amount int64, key string) error {
	if _, err := p.ChargeSellerFee(ctx, sellerID, amount, key); err != nil {
		if status.Code(err).String() == failedPrecondition {
			return refusal.With(fmt.Errorf("%w: %s", ErrInsufficientBalance, err.Error()), map[string]string{"price": refusal.Number(amount)})
		}
		return fmt.Errorf("%w: %s", ErrPaymentUnavailable, err.Error())
	}
	return nil
}

func (s *Service) Subscribe(ctx context.Context, sellerID, planID string) (store.SellerSubscription, error) {
	if strings.TrimSpace(sellerID) == "" || strings.TrimSpace(planID) == "" {
		return store.SellerSubscription{}, ErrInvalidSubscription
	}
	plan, err := s.repo.GetPlanByID(ctx, planID)
	if err != nil {
		return store.SellerSubscription{}, err
	}
	for range maxSubscribeRounds {
		out, attempt, err := s.prepareSubscribe(ctx, sellerID, plan)
		if err != nil || attempt == nil {
			return out, err
		}
		out, done, err := s.settleSubscribe(ctx, sellerID, plan, *attempt)
		if err != nil || done {
			return out, err
		}
	}
	return store.SellerSubscription{}, ErrPaymentUnavailable
}

func (s *Service) prepareSubscribe(ctx context.Context, sellerID string, plan store.Plan) (store.SellerSubscription, *store.ChargeAttempt, error) {
	var out store.SellerSubscription
	var attempt *store.ChargeAttempt
	err := s.repo.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		cur, err := tx.Get(ctx)
		if err != nil {
			return err
		}
		period := store.SubscriptionPeriod{
			PlanID: cur.PlanID, Status: cur.Status, CurrentPeriodStart: cur.CurrentPeriodStart,
			CurrentPeriodEnd: cur.CurrentPeriodEnd, AutoRenew: cur.AutoRenew,
			PendingPlanID: cur.PendingPlanID, PeriodSeq: cur.PeriodSeq,
		}
		active := cur.Status == store.SubscriptionStatusActive && cur.Tier != store.PlanTierFree
		keeps := active && cur.PlanID == plan.ID
		lowers := active && plan.Tier < cur.Tier
		var want store.ChargeAttempt
		if !keeps && !lowers && plan.Price > 0 {
			want = store.ChargeAttempt{PlanID: plan.ID, PeriodSeq: cur.PeriodSeq + 1, Amount: plan.Price}
		}
		prev, booked, err := BookedAttempt(ctx, tx, s.payment, cur, want)
		if err != nil {
			return err
		}
		if booked {
			out, err = s.resumePaid(ctx, tx, prev, plan)
			return err
		}
		if want.PlanID != "" {
			if err := tx.SetAttempt(ctx, want); err != nil {
				return err
			}
			attempt = &want
			return nil
		}
		if err := tx.ClearAttempt(ctx); err != nil {
			return err
		}
		switch {
		case keeps:
			period.AutoRenew = true
			period.PendingPlanID = ""
		case lowers:
			period.PendingPlanID = plan.ID
			period.AutoRenew = true
		default:
			out = cur
			return nil
		}
		out, err = tx.UpdatePeriod(ctx, period)
		return err
	})
	if err != nil {
		return store.SellerSubscription{}, nil, err
	}
	return out, attempt, nil
}

func (s *Service) resumePaid(ctx context.Context, tx store.SubscriptionTx, paid store.ChargeAttempt, requested store.Plan) (store.SellerSubscription, error) {
	term, err := s.repo.GetPlanByID(ctx, paid.PlanID)
	if err != nil {
		return store.SellerSubscription{}, err
	}
	pending := ""
	if requested.Tier < term.Tier {
		pending = requested.ID
	}
	return StartTerm(ctx, tx, term, paid.PeriodSeq, s.nowFn(), true, pending)
}

func (s *Service) settleSubscribe(ctx context.Context, sellerID string, plan store.Plan, attempt store.ChargeAttempt) (store.SellerSubscription, bool, error) {
	var out store.SellerSubscription
	var done bool
	var refused error
	err := s.repo.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		cur, err := tx.Get(ctx)
		if err != nil {
			return err
		}
		open, err := AttemptStillOpen(ctx, tx, cur, attempt)
		if err != nil || !open {
			return err
		}
		err = s.Charge(ctx, sellerID, attempt.Amount, ChargeKey(cur.ID, attempt.PeriodSeq, attempt.PlanID))
		if errors.Is(err, ErrInsufficientBalance) {
			refused = err
			return tx.ClearAttempt(ctx)
		}
		if err != nil {
			return err
		}
		out, err = StartTerm(ctx, tx, plan, attempt.PeriodSeq, s.nowFn(), true, "")
		done = err == nil
		return err
	})
	if err = errors.Join(err, refused); err != nil {
		return store.SellerSubscription{}, false, err
	}
	return out, done, nil
}

func (s *Service) Cancel(ctx context.Context, sellerID string) (store.SellerSubscription, error) {
	if _, err := s.repo.GetActiveSubscriptionBySeller(ctx, sellerID); err != nil {
		if errors.Is(err, store.ErrSubscriptionNotFound) {
			return store.SellerSubscription{}, ErrNoPaidPlan
		}
		return store.SellerSubscription{}, err
	}
	var out store.SellerSubscription
	err := s.repo.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		cur, err := tx.Get(ctx)
		if err != nil {
			return err
		}
		if cur.Status != store.SubscriptionStatusActive || cur.Tier == store.PlanTierFree {
			return ErrNoPaidPlan
		}
		out, err = tx.UpdatePeriod(ctx, store.SubscriptionPeriod{
			PlanID: cur.PlanID, Status: cur.Status, CurrentPeriodStart: cur.CurrentPeriodStart,
			CurrentPeriodEnd: cur.CurrentPeriodEnd, AutoRenew: false, PeriodSeq: cur.PeriodSeq,
		})
		return err
	})
	if err != nil {
		return store.SellerSubscription{}, err
	}
	return out, nil
}

func (s *Service) GetMySubscription(ctx context.Context, sellerID string) (store.SellerSubscription, error) {
	return s.repo.GetActiveSubscriptionBySeller(ctx, sellerID)
}
