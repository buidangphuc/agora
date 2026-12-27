package consumer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
)

const (
	renewalBatch           = 500
	defaultRenewalInterval = time.Minute
)

type RenewalConfig struct {
	RetryWindow time.Duration
	Interval    time.Duration
	Now         func() time.Time
	Logger      *slog.Logger
}

type RenewalSweeper struct {
	repo    subscription.Repository
	payment subscription.PaymentCharger
	cfg     RenewalConfig
	overdue metric.Int64Gauge
}

func NewRenewalSweeper(repo subscription.Repository, payment subscription.PaymentCharger, cfg RenewalConfig) *RenewalSweeper {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Interval <= 0 {
		cfg.Interval = defaultRenewalInterval
	}
	g, err := otel.Meter("promotion/subscription").Int64Gauge("subscription_renewals_overdue",
		metric.WithDescription("Subscriptions past their period end that are still awaiting renewal"))
	if err != nil {
		cfg.Logger.Error("create renewals overdue gauge", "err", err)
	}
	return &RenewalSweeper{repo: repo, payment: payment, cfg: cfg, overdue: g}
}

func (s *RenewalSweeper) Sweep(ctx context.Context) (int, error) {
	now := s.cfg.Now()
	due, err := s.repo.ListDueForRenewal(ctx, now, renewalBatch)
	if err != nil {
		return 0, err
	}
	var overdue int64
	var errs []error
	processed := 0
	for _, d := range due {
		pending, err := s.renew(ctx, d.SellerID, now)
		if err != nil {
			errs = append(errs, err)
			overdue++
			continue
		}
		if pending {
			overdue++
		} else {
			processed++
		}
	}
	if s.overdue != nil {
		s.overdue.Record(ctx, overdue)
	}
	return processed, errors.Join(errs...)
}

func (s *RenewalSweeper) renew(ctx context.Context, sellerID string, now time.Time) (stillOverdue bool, err error) {
	plan, attempt, stillOverdue, err := s.prepare(ctx, sellerID, now)
	if err == nil && attempt != nil {
		stillOverdue, err = s.settle(ctx, sellerID, now, plan, *attempt)
	}
	if errors.Is(err, store.ErrUserErased) {
		return false, nil
	}
	return stillOverdue, err
}

func due(cur store.SellerSubscription, now time.Time) bool {
	return cur.Status == store.SubscriptionStatusActive && !cur.CurrentPeriodEnd.After(now)
}

func renewalTarget(cur store.SellerSubscription) string {
	if cur.PendingPlanID != "" {
		return cur.PendingPlanID
	}
	return cur.PlanID
}

func endTerm(ctx context.Context, tx store.SubscriptionTx, cur store.SellerSubscription, planID, status string) error {
	_, err := tx.UpdatePeriod(ctx, store.SubscriptionPeriod{
		PlanID: planID, Status: status, CurrentPeriodStart: cur.CurrentPeriodStart,
		CurrentPeriodEnd: cur.CurrentPeriodEnd, PeriodSeq: cur.PeriodSeq,
	})
	return err
}

func (s *RenewalSweeper) prepare(ctx context.Context, sellerID string, now time.Time) (plan store.Plan, attempt *store.ChargeAttempt, stillOverdue bool, err error) {
	err = s.repo.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		cur, err := tx.Get(ctx)
		if err != nil {
			return err
		}
		if !due(cur, now) {
			return nil
		}
		account, err := tx.AccountStatus(ctx)
		if err != nil {
			return err
		}
		if account.Suspended(now) {
			stillOverdue = true
			return nil
		}
		endPlan, endStatus := cur.PlanID, store.SubscriptionStatusCancelled
		var want store.ChargeAttempt
		if cur.AutoRenew {
			plan, err = s.repo.GetPlanByID(ctx, renewalTarget(cur))
			if err != nil {
				return err
			}
			endPlan, endStatus = plan.ID, store.SubscriptionStatusExpired
			if plan.Price > 0 {
				want = store.ChargeAttempt{PlanID: plan.ID, PeriodSeq: cur.PeriodSeq + 1, Amount: plan.Price}
			}
		}
		sending := want
		if account.Banned() {
			sending = store.ChargeAttempt{}
		}
		prev, booked, err := subscription.BookedAttempt(ctx, tx, s.payment, cur, sending)
		if errors.Is(err, subscription.ErrPaymentUnavailable) {
			stillOverdue, err = s.deferOrLapse(ctx, tx, cur, now, endStatus, err)
			return err
		}
		if err != nil {
			return err
		}
		if booked {
			paid, err := s.repo.GetPlanByID(ctx, prev.PlanID)
			if err != nil {
				return err
			}
			pending := cur.PendingPlanID
			if pending == paid.ID {
				pending = ""
			}
			_, err = subscription.StartTerm(ctx, tx, paid, prev.PeriodSeq, now, cur.AutoRenew, pending)
			return err
		}
		if account.Banned() {
			endPlan, endStatus = cur.PlanID, store.SubscriptionStatusCancelled
		}
		if account.Banned() || want.PlanID == "" {
			if err := tx.ClearAttempt(ctx); err != nil {
				return err
			}
			return endTerm(ctx, tx, cur, endPlan, endStatus)
		}
		if err := tx.SetAttempt(ctx, want); err != nil {
			return err
		}
		attempt = &want
		return nil
	})
	if err != nil {
		return store.Plan{}, nil, false, err
	}
	return plan, attempt, stillOverdue, nil
}

func (s *RenewalSweeper) settle(ctx context.Context, sellerID string, now time.Time, plan store.Plan, attempt store.ChargeAttempt) (stillOverdue bool, err error) {
	err = s.repo.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		cur, err := tx.Get(ctx)
		if err != nil {
			return err
		}
		if !due(cur, now) {
			return nil
		}
		open, err := subscription.AttemptStillOpen(ctx, tx, cur, attempt)
		if err != nil {
			return err
		}
		if !open || !cur.AutoRenew || renewalTarget(cur) != attempt.PlanID {
			stillOverdue = true
			return nil
		}
		account, err := tx.AccountStatus(ctx)
		if err != nil {
			return err
		}
		if account.Suspended(now) {
			stillOverdue = true
			return nil
		}
		if account.Banned() {
			_, booked, err := subscription.BookedAttempt(ctx, tx, s.payment, cur, store.ChargeAttempt{})
			if errors.Is(err, subscription.ErrPaymentUnavailable) {
				stillOverdue, err = s.deferOrLapse(ctx, tx, cur, now, store.SubscriptionStatusCancelled, err)
				return err
			}
			if err != nil {
				return err
			}
			if booked {
				_, err = subscription.StartTerm(ctx, tx, plan, attempt.PeriodSeq, now, true, "")
				return err
			}
			if err := tx.ClearAttempt(ctx); err != nil {
				return err
			}
			return endTerm(ctx, tx, cur, cur.PlanID, store.SubscriptionStatusCancelled)
		}
		cerr := subscription.Charge(ctx, s.payment, sellerID, attempt.Amount, subscription.ChargeKey(cur.ID, attempt.PeriodSeq, attempt.PlanID))
		switch {
		case cerr == nil:
			_, err = subscription.StartTerm(ctx, tx, plan, attempt.PeriodSeq, now, true, "")
			return err
		case errors.Is(cerr, subscription.ErrInsufficientBalance):
			s.cfg.Logger.WarnContext(ctx, "subscription renewal lapsed", "subscription_id", cur.ID, "err", cerr)
			if err := tx.ClearAttempt(ctx); err != nil {
				return err
			}
			return endTerm(ctx, tx, cur, cur.PlanID, store.SubscriptionStatusExpired)
		default:
			stillOverdue, err = s.deferOrLapse(ctx, tx, cur, now, store.SubscriptionStatusExpired, cerr)
			return err
		}
	})
	return stillOverdue, err
}

func (s *RenewalSweeper) deferOrLapse(ctx context.Context, tx store.SubscriptionTx, cur store.SellerSubscription, now time.Time, status string, cause error) (stillOverdue bool, err error) {
	if now.Sub(cur.CurrentPeriodEnd) < s.cfg.RetryWindow {
		s.cfg.Logger.WarnContext(ctx, "subscription renewal charge failed, will retry", "subscription_id", cur.ID, "err", cause)
		return true, nil
	}
	s.cfg.Logger.WarnContext(ctx, "subscription renewal lapsed", "subscription_id", cur.ID, "err", cause)
	return false, endTerm(ctx, tx, cur, cur.PlanID, status)
}

func (s *RenewalSweeper) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()
	for {
		n, err := s.Sweep(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			s.cfg.Logger.ErrorContext(ctx, "subscription renewal sweep failed", "err", err)
		case n > 0:
			s.cfg.Logger.InfoContext(ctx, "subscriptions processed", "count", n)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
